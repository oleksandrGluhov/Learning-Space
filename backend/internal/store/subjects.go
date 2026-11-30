package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

type Subject struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Color     *string   `json:"color"`
	Position  int       `json:"position"`
	CreatedAt time.Time `json:"createdAt"`
	Files     []File    `json:"files"`
}

// SubjectPatch — поля, які треба змінити (nil = не чіпати).
// Порожній рядок у Color прибирає колір.
type SubjectPatch struct {
	Name     *string
	Color    *string
	Position *int
}

// ListSubjects повертає всі предмети разом з їхніми файлами (для меню).
func (s *Store) ListSubjects(ctx context.Context) ([]Subject, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, name, color, position, created_at
		   FROM subjects
		  ORDER BY position, id`)
	if err != nil {
		return nil, err
	}
	subjects, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Subject, error) {
		var sub Subject
		err := r.Scan(&sub.ID, &sub.Name, &sub.Color, &sub.Position, &sub.CreatedAt)
		sub.Files = []File{}
		return sub, err
	})
	if err != nil {
		return nil, err
	}

	index := make(map[int64]int, len(subjects))
	for i, sub := range subjects {
		index[sub.ID] = i
	}

	files, err := s.listAllFiles(ctx)
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		if i, ok := index[f.SubjectID]; ok {
			subjects[i].Files = append(subjects[i].Files, f)
		}
	}
	return subjects, nil
}

func (s *Store) CreateSubject(ctx context.Context, name string, color *string) (Subject, error) {
	var sub Subject
	err := s.pool.QueryRow(ctx,
		`INSERT INTO subjects (name, color, position)
		 VALUES ($1, NULLIF($2::text, ''), (SELECT COALESCE(MAX(position), 0) + 1 FROM subjects))
		 RETURNING id, name, color, position, created_at`,
		name, color,
	).Scan(&sub.ID, &sub.Name, &sub.Color, &sub.Position, &sub.CreatedAt)
	if err != nil {
		if pgCode(err) == pgUniqueViolation {
			return Subject{}, ErrConflict
		}
		return Subject{}, err
	}
	sub.Files = []File{}
	return sub, nil
}

// GetSubject повертає предмет без файлів (для підказки моделі й прив'язки нотаток).
func (s *Store) GetSubject(ctx context.Context, id int64) (Subject, error) {
	var sub Subject
	err := s.pool.QueryRow(ctx,
		`SELECT id, name, color, position, created_at FROM subjects WHERE id = $1`, id,
	).Scan(&sub.ID, &sub.Name, &sub.Color, &sub.Position, &sub.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Subject{}, ErrNotFound
		}
		return Subject{}, err
	}
	sub.Files = []File{}
	return sub, nil
}

func (s *Store) SubjectExists(ctx context.Context, id int64) (bool, error) {
	var exists bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM subjects WHERE id = $1)`, id).Scan(&exists)
	return exists, err
}

func (s *Store) UpdateSubject(ctx context.Context, id int64, p SubjectPatch) (Subject, error) {
	var sub Subject
	err := s.pool.QueryRow(ctx,
		`UPDATE subjects
		    SET name       = COALESCE($2, name),
		        color      = CASE WHEN $3::text IS NULL THEN color ELSE NULLIF($3::text, '') END,
		        position   = COALESCE($4, position),
		        updated_at = now()
		  WHERE id = $1
		  RETURNING id, name, color, position, created_at`,
		id, p.Name, p.Color, p.Position,
	).Scan(&sub.ID, &sub.Name, &sub.Color, &sub.Position, &sub.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Subject{}, ErrNotFound
		}
		if pgCode(err) == pgUniqueViolation {
			return Subject{}, ErrConflict
		}
		return Subject{}, err
	}

	files, err := s.listFilesBySubject(ctx, id)
	if err != nil {
		return Subject{}, err
	}
	sub.Files = files
	return sub, nil
}

// DeleteSubject видаляє предмет; файли в БД зникають каскадом.
func (s *Store) DeleteSubject(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM subjects WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
