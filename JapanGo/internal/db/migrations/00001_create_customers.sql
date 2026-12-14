-- +goose Up
CREATE TABLE customers (
    id                 BIGSERIAL PRIMARY KEY,
    telegram_id        BIGINT      NOT NULL UNIQUE,
    chat_id            BIGINT      NOT NULL,
    language           TEXT        NOT NULL DEFAULT '' CHECK (language IN ('', 'ru', 'en')),
    step               TEXT        NOT NULL DEFAULT 'language' CHECK (step IN ('language', 'terms', 'name', 'phone', 'ready')),
    terms_version      TEXT        NOT NULL DEFAULT '',
    terms_accepted_at  TIMESTAMPTZ,
    full_name          TEXT        NOT NULL DEFAULT '',
    phone              TEXT        NOT NULL DEFAULT '',
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE customers;
