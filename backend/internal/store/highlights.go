package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// Rect — прямокутник на сторінці в частках (0..1) її ширини і висоти.
type Rect struct {
	X float64 `json:"x" binding:"min=0,max=1"`
	Y float64 `json:"y" binding:"min=0,max=1"`
	W float64 `json:"w" binding:"min=0,max=1"`
	H float64 `json:"h" binding:"min=0,max=1"`
}

type Highlight struct {
	ID        int64     `json:"id"`
	FileID    int64     `json:"fileId"`
	Page      int       `json:"page"` // номер сторінки, з 1
	Color     string    `json:"color"`
	Rects     []Rect    `json:"rects"`
	CreatedAt time.Time `json:"createdAt"`
}

const highlightColumns = `id, file_id, page, color, rects, created_at`

func scanHighlight(r pgx.CollectableRow) (Highlight, error) {
	var h Highlight
	err := r.Scan(&h.ID, &h.FileID, &h.Page, &h.Color, &h.Rects, &h.CreatedAt)
	return h, err
}

func (s *Store) ListHighlights(ctx context.Context, fileID int64) ([]Highlight, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+highlightColumns+` FROM highlights WHERE file_id = $1 ORDER BY page, id`, fileID)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, scanHighlight)
	if list == nil {
		list = []Highlight{}
	}
	return list, err
}

func (s *Store) CreateHighlight(ctx context.Context, h Highlight) (Highlight, error) {
	rows, err := s.pool.Query(ctx,
		`INSERT INTO highlights (file_id, page, color, rects) VALUES ($1, $2, $3, $4)
		 RETURNING `+highlightColumns,
		h.FileID, h.Page, h.Color, h.Rects)
	if err != nil {
		return Highlight{}, mapFileErr(err)
	}
	created, err := pgx.CollectOneRow(rows, scanHighlight)
	if err != nil {
		return Highlight{}, mapFileErr(err)
	}
	return created, nil
}

func (s *Store) DeleteHighlight(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM highlights WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
