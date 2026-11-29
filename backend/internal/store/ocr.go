package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// Стани розпізнавання файлу (files.ocr_status).
const (
	OCRRunning = "running"
	OCRDone    = "done"
	OCRFailed  = "failed"
)

// OCRWord — розпізнане слово. X, Y, W, H — частки (0..1) ширини і висоти сторінки,
// відлік від лівого верхнього кута (як store.Rect), тож не залежать від зуму.
type OCRWord struct {
	Text string  `json:"text"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	W    float64 `json:"w"`
	H    float64 `json:"h"`
	Line int     `json:"line"` // номер рядка на сторінці з 0, у порядку читання
}

// OCRPage — розпізнані слова однієї сторінки (номер з 1).
type OCRPage struct {
	FileID int64     `json:"fileId"`
	Page   int       `json:"page"`
	Words  []OCRWord `json:"words"`
}

// StartOCR атомарно переводить файл у стан running, якщо розпізнавання для нього дозволене:
// документ без тексту, сторінок від 1 до maxPages, розпізнавання ще не йде і не завершене.
// Якщо умови не виконані, повертає (поточний файл, false, nil), щоб обробник вибрав повідомлення;
// якщо файлу немає, ErrNotFound. Одна умовна UPDATE гарантує, що паралельні запуски виграє лише один.
func (s *Store) StartOCR(ctx context.Context, id int64, maxPages int) (File, bool, error) {
	rows, err := s.pool.Query(ctx,
		`UPDATE files SET ocr_status = 'running', ocr_error = NULL
		 WHERE id = $1 AND has_text = false AND page_count BETWEEN 1 AND $2
		   AND (ocr_status IS NULL OR ocr_status = 'failed')
		 RETURNING `+fileColumns, id, maxPages)
	if err != nil {
		return File{}, false, err
	}
	f, err := pgx.CollectOneRow(rows, scanFile)
	if err == nil {
		return f, true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return File{}, false, err
	}
	current, err := s.GetFile(ctx, id)
	if err != nil {
		return File{}, false, err
	}
	return current, false, nil
}

// SaveOCRPage зберігає слова сторінки. Уже збережена сторінка не дублюється і не перезаписується.
func (s *Store) SaveOCRPage(ctx context.Context, fileID int64, page int, words []OCRWord) error {
	if words == nil {
		words = []OCRWord{}
	}
	_, err := s.pool.Exec(ctx,
		`INSERT INTO ocr_pages (file_id, page, words) VALUES ($1, $2, $3)
		 ON CONFLICT (file_id, page) DO NOTHING`,
		fileID, page, words)
	return mapFileErr(err)
}

// ListOCRPages віддає розпізнані сторінки файлу за зростанням номера.
func (s *Store) ListOCRPages(ctx context.Context, fileID int64) ([]OCRPage, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT file_id, page, words FROM ocr_pages WHERE file_id = $1 ORDER BY page`, fileID)
	if err != nil {
		return nil, err
	}
	pages, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (OCRPage, error) {
		var p OCRPage
		err := r.Scan(&p.FileID, &p.Page, &p.Words)
		return p, err
	})
	if pages == nil {
		pages = []OCRPage{}
	}
	return pages, err
}

// CompleteOCR ставить done, лише якщо збережено всі сторінки файлу.
func (s *Store) CompleteOCR(ctx context.Context, fileID int64) (bool, error) {
	tag, err := s.pool.Exec(ctx,
		`UPDATE files SET ocr_status = 'done', ocr_error = NULL
		 WHERE id = $1 AND ocr_status = 'running'
		   AND page_count = (SELECT count(*) FROM ocr_pages WHERE file_id = $1)`, fileID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// FailOCR ставить failed і коротке повідомлення (не довше 200 символів), щоб його можна було
// показати в інтерфейсі без обрізання.
func (s *Store) FailOCR(ctx context.Context, fileID int64, msg string) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE files SET ocr_status = 'failed', ocr_error = left($2, 200)
		 WHERE id = $1 AND ocr_status = 'running'`, fileID, msg)
	return err
}

// ResetRunningOCR переводить усі розпізнавання, що лишились у стані running, у failed з повідомленням msg.
// Викликається при старті, до воркера і сервера: після перезапуску процесу жодне розпізнавання насправді
// не йде, а черга в пам'яті втрачена. Повертає кількість змінених файлів.
func (s *Store) ResetRunningOCR(ctx context.Context, msg string) (int64, error) {
	tag, err := s.pool.Exec(ctx,
		`UPDATE files SET ocr_status = 'failed', ocr_error = left($1, 200)
		 WHERE ocr_status = 'running'`, msg)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// OCRPageNumbers віддає номери сторінок файлу, які вже розпізнані й збережені (порожня мапа, не nil).
// За ними повторний запуск пропускає зроблене.
func (s *Store) OCRPageNumbers(ctx context.Context, fileID int64) (map[int]bool, error) {
	rows, err := s.pool.Query(ctx, `SELECT page FROM ocr_pages WHERE file_id = $1`, fileID)
	if err != nil {
		return nil, err
	}
	pages, err := pgx.CollectRows(rows, pgx.RowTo[int])
	if err != nil {
		return nil, err
	}
	saved := make(map[int]bool, len(pages))
	for _, p := range pages {
		saved[p] = true
	}
	return saved, nil
}
