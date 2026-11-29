-- +goose Up
-- Виділення кольором у PDF. Координати прямокутників — частки (0..1) ширини і висоти сторінки,
-- тому вони не залежать від зуму.
CREATE TABLE highlights (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    file_id    bigint      NOT NULL REFERENCES files (id) ON DELETE CASCADE,
    page       int         NOT NULL,
    color      text        NOT NULL,
    rects      jsonb       NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX highlights_file_idx ON highlights (file_id);

-- +goose Down
DROP TABLE highlights;
