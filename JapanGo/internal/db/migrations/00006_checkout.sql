-- +goose Up
-- Checkout asks for name and phone in the middle of a purchase, remembering which Quote it is for.
ALTER TABLE customers ADD COLUMN pending_quote_id BIGINT REFERENCES quotes (id);
ALTER TABLE customers DROP CONSTRAINT customers_step_check;
ALTER TABLE customers ADD CONSTRAINT customers_step_check CHECK (step IN ('language', 'terms', 'ready', 'name', 'phone'));

-- The payment method the Customer picked at checkout; empty until they choose.
ALTER TABLE quotes ADD COLUMN payment_method TEXT NOT NULL DEFAULT '' CHECK (payment_method IN ('', 'USDT', 'RUB', 'CNY'));

-- +goose Down
ALTER TABLE quotes DROP COLUMN payment_method;
UPDATE customers SET step = 'ready' WHERE step IN ('name', 'phone');
ALTER TABLE customers DROP CONSTRAINT customers_step_check;
ALTER TABLE customers ADD CONSTRAINT customers_step_check CHECK (step IN ('language', 'terms', 'ready'));
ALTER TABLE customers DROP COLUMN pending_quote_id;
