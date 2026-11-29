package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"learnin-space/internal/ai"
	"learnin-space/internal/api"
	"learnin-space/internal/config"
	"learnin-space/internal/db"
	"learnin-space/internal/ocr"
	"learnin-space/internal/store"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("конфігурація: %v", err)
	}
	// fmt.Printf("Конфігурація: %+v\n", cfg)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("база даних: %v", err)
	}
	defer pool.Close()

	if err := db.Migrate(cfg.DatabaseURL); err != nil {
		log.Fatalf("міграції: %v", err)
	}

	if err := os.MkdirAll(cfg.UploadDir, 0o755); err != nil {
		log.Fatalf("папка завантажень: %v", err)
	}

	// Інтерфейс лишаємо nil (а не "типізованим nil"), якщо ключа немає.
	var aiClient ai.Client
	if cfg.AIAPIKey != "" {
		aiClient = ai.NewNIM(cfg.AIAPIKey, cfg.AIModel, cfg.AIBaseURL)
		log.Println("ШІ увімкнено, модель:", cfg.AIModel, "сервіс:", cfg.AIBaseURL)
	} else {
		log.Println("ШІ вимкнено: AI_API_KEY не задано")
	}

	// Один store на воркер і роутер. Без tesseract і Poppler бекенд не стартує.
	st := store.New(pool)
	engine := ocr.NewTesseract(cfg.TesseractPath, cfg.PopplerPath)
	if err := engine.Check(ctx); err != nil {
		log.Fatalf("розпізнавання: %v", err)
	}
	// Після перезапуску жодне розпізнавання не йде, а черга в пам'яті втрачена: «триває» стає «помилка».
	// Користувач запускає знову через «Повторити». Це має статись до воркера і сервера.
	if n, err := st.ResetRunningOCR(ctx, ocr.MsgInterrupted); err != nil {
		log.Fatalf("скидання статусів розпізнавання: %v", err)
	} else if n > 0 {
		log.Printf("розпізнавання перервано перезапуском: %d файл(ів) позначено як помилку", n)
	}
	worker := ocr.NewWorker(engine, st)
	workerDone := make(chan struct{})
	go func() {
		defer close(workerDone)
		worker.Run(ctx)
	}()
	log.Println("розпізнавання тексту увімкнено (tesseract, мови ukr+eng)")

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           api.NewRouter(st, cfg, aiClient, worker),
		ReadHeaderTimeout: 10 * time.Second, // без Read/WriteTimeout: великі PDF вантажаться довго
	}

	go func() {
		log.Println("backend listening on", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("сервер: %v", err)
		}
	}()

	<-ctx.Done()
	log.Println("зупиняюсь...")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("graceful shutdown: %v", err)
	}
	// ctx уже скасовано, тож воркер зупиняє дочірні процеси через їхні контексти; чекаємо, поки він вийде.
	select {
	case <-workerDone:
	case <-shutdownCtx.Done():
		log.Println("воркер розпізнавання не встиг зупинитись")
	}
}
