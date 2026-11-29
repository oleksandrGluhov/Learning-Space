-- +goose Up
-- Розпізнавання тексту у PDF без текстового шару.
-- Нові колонки files nullable без значень за замовчуванням: NULL означає файл, завантажений до появи
-- розпізнавання (або перевірка не вдалася), такі файли не дозаповнюються.
-- Слова зберігаються на сторінку: координати кожного слова — частки (0..1) ширини і висоти сторінки
-- від лівого верхнього кута, як і в highlights, тому не залежать від зуму.
ALTER TABLE files
    ADD COLUMN has_text   boolean,
    ADD COLUMN page_count int,
    ADD COLUMN ocr_status text CHECK (ocr_status IN ('running', 'done', 'failed')),
    ADD COLUMN ocr_error  text;

CREATE TABLE ocr_pages (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    file_id    bigint      NOT NULL REFERENCES files (id) ON DELETE CASCADE,
    page       int         NOT NULL CHECK (page >= 1),
    words      jsonb       NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (file_id, page)
);

-- +goose Down
DROP TABLE ocr_pages;
ALTER TABLE files
    DROP COLUMN ocr_error,
    DROP COLUMN ocr_status,
    DROP COLUMN page_count,
    DROP COLUMN has_text;
