-- +goose Up
CREATE TABLE quotes (
    id                 BIGSERIAL PRIMARY KEY,
    request_id         BIGINT      NOT NULL REFERENCES requests (id),
    status             TEXT        NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'expired', 'cancelled')),
    listing_jpy        BIGINT      NOT NULL,
    service_fee_jpy    BIGINT      NOT NULL,
    transit_fee_jpy    BIGINT      NOT NULL,
    domestic_jpy       BIGINT      NOT NULL DEFAULT 0,
    -- Seller-to-Japan-Warehouse shipping was unknown; it moves to the Shipping payment.
    domestic_deferred  BOOLEAN     NOT NULL DEFAULT FALSE,
    total_jpy          BIGINT      NOT NULL,
    -- Total per payment currency in its smallest unit, and the exact rates used. Fixed at issue.
    amounts            JSONB       NOT NULL,
    rates              JSONB       NOT NULL,
    created_at         TIMESTAMPTZ NOT NULL,
    expires_at         TIMESTAMPTZ NOT NULL
);
CREATE UNIQUE INDEX quotes_one_active_per_request ON quotes (request_id) WHERE status = 'active';

-- +goose Down
DROP TABLE quotes;
