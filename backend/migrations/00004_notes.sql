-- +goose Up
-- Нотатки в markdown. Належать предмету; створює їх ШІ-агент у чаті.
CREATE TABLE notes (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    subject_id bigint      NOT NULL REFERENCES subjects (id) ON DELETE CASCADE,
    title      text        NOT NULL,
    body       text        NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX notes_subject_idx ON notes (subject_id, id);

-- +goose Down
DROP TABLE notes;
