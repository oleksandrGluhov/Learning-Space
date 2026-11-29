package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

type File struct {
	ID           int64     `json:"id"`
	SubjectID    int64     `json:"subjectId"`
	Name         string    `json:"name"`
	OriginalName string    `json:"originalName"`
	StoredName   string    `json:"-"` // ім'я на диску, клієнту не показуємо
	MimeType     string    `json:"mimeType"`
	SizeBytes    int64     `json:"sizeBytes"`
	Position     int       `json:"position"`
	CreatedAt    time.Time `json:"createdAt"`

	// Розпізнавання. nil (NULL) — файл завантажено до появи розпізнавання або перевірка не вдалася.
	HasText   *bool   `json:"hasText"`   // чи є в документі текст (false — скан)
	PageCount *int    `json:"pageCount"` // кількість сторінок
	OCRStatus *string `json:"ocrStatus"` // nil, running, done або failed
	OCRError  *string `json:"ocrError"`  // коротке узагальнене повідомлення про помилку
}

const fileColumns = `id, subject_id, name, original_name, stored_name, mime_type, size_bytes, position, created_at,
	has_text, page_count, ocr_status, ocr_error`

func scanFile(r pgx.CollectableRow) (File, error) {
	var f File
	err := r.Scan(&f.ID, &f.SubjectID, &f.Name, &f.OriginalName, &f.StoredName,
		&f.MimeType, &f.SizeBytes, &f.Position, &f.CreatedAt,
		&f.HasText, &f.PageCount, &f.OCRStatus, &f.OCRError)
	return f, err
}

func (s *Store) listAllFiles(ctx context.Context) ([]File, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+fileColumns+` FROM files ORDER BY subject_id, position, id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanFile)
}

func (s *Store) listFilesBySubject(ctx context.Context, subjectID int64) ([]File, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+fileColumns+` FROM files WHERE subject_id = $1 ORDER BY position, id`, subjectID)
	if err != nil {
		return nil, err
	}
	files, err := pgx.CollectRows(rows, scanFile)
	if files == nil {
		files = []File{}
	}
	return files, err
}

// CreateFile додає запис про файл в кінець списку предмета.
func (s *Store) CreateFile(ctx context.Context, f File) (File, error) {
	row, err := s.pool.Query(ctx,
		`INSERT INTO files (subject_id, name, original_name, stored_name, mime_type, size_bytes, position, has_text, page_count)
		 VALUES ($1, $2, $3, $4, $5, $6,
		         (SELECT COALESCE(MAX(position), 0) + 1 FROM files WHERE subject_id = $1), $7, $8)
		 RETURNING `+fileColumns,
		f.SubjectID, f.Name, f.OriginalName, f.StoredName, f.MimeType, f.SizeBytes, f.HasText, f.PageCount)
	if err != nil {
		return File{}, mapFileErr(err)
	}
	created, err := pgx.CollectOneRow(row, scanFile)
	if err != nil {
		return File{}, mapFileErr(err)
	}
	return created, nil
}

func (s *Store) GetFile(ctx context.Context, id int64) (File, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+fileColumns+` FROM files WHERE id = $1`, id)
	if err != nil {
		return File{}, err
	}
	f, err := pgx.CollectOneRow(rows, scanFile)
	if errors.Is(err, pgx.ErrNoRows) {
		return File{}, ErrNotFound
	}
	return f, err
}

func (s *Store) RenameFile(ctx context.Context, id int64, name string) (File, error) {
	rows, err := s.pool.Query(ctx,
		`UPDATE files SET name = $2 WHERE id = $1 RETURNING `+fileColumns, id, name)
	if err != nil {
		return File{}, err
	}
	f, err := pgx.CollectOneRow(rows, scanFile)
	if errors.Is(err, pgx.ErrNoRows) {
		return File{}, ErrNotFound
	}
	return f, err
}

// DeleteFile видаляє запис і повертає його, щоб викликач міг прибрати файл з диска.
func (s *Store) DeleteFile(ctx context.Context, id int64) (File, error) {
	rows, err := s.pool.Query(ctx, `DELETE FROM files WHERE id = $1 RETURNING `+fileColumns, id)
	if err != nil {
		return File{}, err
	}
	f, err := pgx.CollectOneRow(rows, scanFile)
	if errors.Is(err, pgx.ErrNoRows) {
		return File{}, ErrNotFound
	}
	return f, err
}

func mapFileErr(err error) error {
	if pgCode(err) == pgForeignKeyViolation {
		return ErrNotFound // предмета не існує
	}
	return err
}

// SubjectFileIDs віддає id файлів предмета (порожній зріз, не nil, якщо файлів або предмета немає).
// Потрібне, щоб зупинити розпізнавання файлів предмета перед видаленням його папки.
func (s *Store) SubjectFileIDs(ctx context.Context, subjectID int64) ([]int64, error) {
	rows, err := s.pool.Query(ctx, `SELECT id FROM files WHERE subject_id = $1 ORDER BY id`, subjectID)
	if err != nil {
		return nil, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if ids == nil {
		ids = []int64{}
	}
	return ids, err
}
