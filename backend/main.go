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

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           api.NewRouter(store.New(pool), cfg, aiClient, nil),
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
}
