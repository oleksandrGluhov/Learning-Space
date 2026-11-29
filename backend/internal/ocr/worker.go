package ocr

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"

	"learnin-space/internal/store"
)

// MaxPages — найбільше сторінок у документі, який ми погоджуємось розпізнавати.
const MaxPages = 2000

// MsgQueueFull — повідомлення, коли черга розпізнавання заповнена.
const MsgQueueFull = "черга розпізнавання переповнена, спробуйте пізніше"

// ErrQueueFull повертає Enqueue, коли черга заповнена.
var ErrQueueFull = errors.New(MsgQueueFull)

// Місткість черги в пам'яті.
const queueSize = 64

// MsgInterrupted — повідомлення для файлів, розпізнавання яких обірвав перезапуск сервера.
const MsgInterrupted = "розпізнавання перервано перезапуском сервера"

// Узагальнені повідомлення для користувача. Сирі помилки движка йдуть лише в лог:
// вони можуть містити шляхи на диску.
const (
	msgPageFailed  = "не вдалося розпізнати сторінку %d"
	msgSaveFailed  = "не вдалося зберегти розпізнаний текст"
	msgMissingFile = "файл відсутній на диску"
	msgIncomplete  = "розпізнано не всі сторінки"
)

// Job — завдання на розпізнавання одного файлу.
type Job struct {
	FileID    int64
	Path      string
	PageCount int
}

// Worker розпізнає по одному файлу за раз; решта завдань чекають у черзі в пам'яті.
type Worker struct {
	engine Engine
	store  *store.Store
	queue  chan Job
}

func NewWorker(engine Engine, s *store.Store) *Worker {
	return &Worker{engine: engine, store: s, queue: make(chan Job, queueSize)}
}

// Run обробляє чергу, доки ctx не скасовано.
func (w *Worker) Run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case job := <-w.queue:
			w.process(ctx, job)
		}
	}
}

// Enqueue ставить завдання в чергу без очікування; ErrQueueFull, якщо місця немає.
func (w *Worker) Enqueue(job Job) error {
	select {
	case w.queue <- job:
		return nil
	default:
		return ErrQueueFull
	}
}

// Inspect віддає результат перевірки документа движком (викликається при завантаженні).
func (w *Worker) Inspect(ctx context.Context, pdfPath string) (Info, error) {
	return w.engine.Inspect(ctx, pdfPath)
}

// process розпізнає всі сторінки файлу. Кожна сторінка зберігається одразу після розпізнавання,
// тож повтор після помилки не губить зроблене; done ставиться, лише коли є всі сторінки.
func (w *Worker) process(ctx context.Context, job Job) {
	jobCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	if _, err := os.Stat(job.Path); err != nil {
		log.Printf("розпізнавання файлу %d: %v", job.FileID, err)
		w.fail(ctx, job.FileID, msgMissingFile)
		return
	}

	// Повторний запуск після помилки розпізнає лише сторінки, яких ще немає в базі.
	saved, err := w.store.OCRPageNumbers(jobCtx, job.FileID)
	if err != nil {
		if jobCtx.Err() != nil {
			return
		}
		log.Printf("розпізнавання файлу %d, збережені сторінки: %v", job.FileID, err)
		w.fail(ctx, job.FileID, msgSaveFailed)
		return
	}

	for page := 1; page <= job.PageCount; page++ {
		if saved[page] {
			continue
		}
		words, err := w.engine.RecognizePage(jobCtx, job.Path, page)
		if err != nil {
			if jobCtx.Err() != nil {
				return // зупинка або скасування: статус не чіпаємо
			}
			log.Printf("розпізнавання файлу %d, сторінка %d: %v", job.FileID, page, err)
			w.fail(ctx, job.FileID, fmt.Sprintf(msgPageFailed, page))
			return
		}
		if err := w.store.SaveOCRPage(jobCtx, job.FileID, page, words); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				return // файл видалено під час розпізнавання
			}
			if jobCtx.Err() != nil {
				return
			}
			log.Printf("розпізнавання файлу %d, збереження сторінки %d: %v", job.FileID, page, err)
			w.fail(ctx, job.FileID, msgSaveFailed)
			return
		}
	}

	done, err := w.store.CompleteOCR(ctx, job.FileID)
	if err != nil {
		log.Printf("розпізнавання файлу %d, завершення: %v", job.FileID, err)
		w.fail(ctx, job.FileID, msgSaveFailed)
		return
	}
	if !done {
		w.fail(ctx, job.FileID, msgIncomplete)
	}
}

// fail ставить статус failed; помилку запису статусу тільки логуємо.
func (w *Worker) fail(ctx context.Context, fileID int64, msg string) {
	if err := w.store.FailOCR(ctx, fileID, msg); err != nil {
		log.Printf("розпізнавання файлу %d: не вдалося записати помилку: %v", fileID, err)
	}
}
