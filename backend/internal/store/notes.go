package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// Note — нотатка предмета; Body — markdown.
type Note struct {
	ID        int64     `json:"id"`
	SubjectID int64     `json:"subjectId"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"createdAt"`
}

const noteColumns = `id, subject_id, title, body, created_at`

func scanNote(r pgx.CollectableRow) (Note, error) {
	var n Note
	err := r.Scan(&n.ID, &n.SubjectID, &n.Title, &n.Body, &n.CreatedAt)
	return n, err
}

// ListNotes віддає нотатки предмета від старих до нових. Тіло не віддається: список потрібен для меню.
func (s *Store) ListNotes(ctx context.Context, subjectID int64) ([]Note, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, subject_id, title, ''::text, created_at FROM notes WHERE subject_id = $1 ORDER BY id`, subjectID)
	if err != nil {
		return nil, err
	}
	notes, err := pgx.CollectRows(rows, scanNote)
	if notes == nil {
		notes = []Note{}
	}
	return notes, err
}

func (s *Store) GetNote(ctx context.Context, id int64) (Note, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+noteColumns+` FROM notes WHERE id = $1`, id)
	if err != nil {
		return Note{}, err
	}
	n, err := pgx.CollectOneRow(rows, scanNote)
	if errors.Is(err, pgx.ErrNoRows) {
		return Note{}, ErrNotFound
	}
	return n, err
}

// CreateNote зберігає нотатку; якщо предмета немає, повертає ErrNotFound.
func (s *Store) CreateNote(ctx context.Context, n Note) (Note, error) {
	rows, err := s.pool.Query(ctx,
		`INSERT INTO notes (subject_id, title, body) VALUES ($1, $2, $3) RETURNING `+noteColumns,
		n.SubjectID, n.Title, n.Body)
	if err != nil {
		return Note{}, err
	}
	created, err := pgx.CollectOneRow(rows, scanNote)
	if err != nil {
		if pgCode(err) == pgForeignKeyViolation {
			return Note{}, ErrNotFound
		}
		return Note{}, err
	}
	return created, nil
}

func (s *Store) DeleteNote(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM notes WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
