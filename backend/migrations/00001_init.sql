-- +goose Up
CREATE TABLE subjects (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name       text        NOT NULL,
    color      text,
    position   int         NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

-- назва предмета унікальна без урахування регістру
CREATE UNIQUE INDEX subjects_name_lower_key ON subjects (lower(name));

CREATE TABLE files (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    subject_id    bigint      NOT NULL REFERENCES subjects (id) ON DELETE CASCADE,
    name          text        NOT NULL,
    original_name text        NOT NULL,
    stored_name   text        NOT NULL UNIQUE,
    mime_type     text        NOT NULL,
    size_bytes    bigint      NOT NULL,
    position      int         NOT NULL DEFAULT 0,
    created_at    timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX files_subject_position_idx ON files (subject_id, position);

-- +goose Down
DROP TABLE files;
DROP TABLE subjects;
