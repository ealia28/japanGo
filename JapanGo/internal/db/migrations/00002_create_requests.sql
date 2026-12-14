-- +goose Up
CREATE TABLE requests (
    id              BIGSERIAL PRIMARY KEY,
    customer_id     BIGINT      NOT NULL REFERENCES customers (id),
    marketplace     TEXT        NOT NULL CHECK (marketplace IN ('mercari')),
    item_id         TEXT        NOT NULL,
    url             TEXT        NOT NULL,
    status          TEXT        NOT NULL DEFAULT 'request',
    -- Snapshot of the Listing taken when the link arrived; never updated.
    title           TEXT        NOT NULL DEFAULT '',
    price_jpy       BIGINT,
    photo_url       TEXT        NOT NULL DEFAULT '',
    -- True when the page could not be read and the Operator must enter the data.
    reading_failed  BOOLEAN     NOT NULL DEFAULT FALSE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX requests_customer_idx ON requests (customer_id, created_at DESC);

-- +goose Down
DROP TABLE requests;
