// Package ocr розпізнає текст у PDF без текстового шару. Решта коду залежить лише від інтерфейсу Engine,
// тож Tesseract можна підміняти фейком у тестах (так само, як ai.Client).
package ocr

import (
	"context"

	"learnin-space/internal/store"
)

// Info — що движок дізнався про документ при завантаженні.
type Info struct {
	// HasText — true, щойно в документі є бодай один непробільний символ тексту (на будь-якій сторінці).
	HasText   bool
	PageCount int
}

// Engine — те, що потрібно решті застосунку від движка розпізнавання.
type Engine interface {
	// Inspect рахує сторінки й перевіряє, чи є в документі текстовий шар.
	Inspect(ctx context.Context, pdfPath string) (Info, error)
	// RecognizePage розпізнає одну сторінку (з 1). Координати слів — частки (0..1) сторінки.
	RecognizePage(ctx context.Context, pdfPath string, page int) ([]store.OCRWord, error)
}
