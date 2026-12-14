-- +goose Up
-- What the Operator adds when reviewing a Request: the fields a page read cannot give.
ALTER TABLE requests
    ADD COLUMN condition      TEXT   NOT NULL DEFAULT '' CHECK (condition IN ('', 'new', 'like_new', 'good', 'fair', 'poor', 'bad')),
    ADD COLUMN shipping       TEXT   NOT NULL DEFAULT '' CHECK (shipping IN ('', 'seller', 'buyer_known', 'buyer_unknown')),
    ADD COLUMN shipping_jpy   BIGINT CHECK (shipping_jpy IS NULL OR shipping_jpy >= 0),
    ADD COLUMN availability   TEXT   NOT NULL DEFAULT '' CHECK (availability IN ('', 'available', 'unavailable')),
    ADD COLUMN reject_reason  TEXT   NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE requests
    DROP COLUMN condition, DROP COLUMN shipping, DROP COLUMN shipping_jpy,
    DROP COLUMN availability, DROP COLUMN reject_reason;
