-- +goose Up
-- Full name and phone are now asked at checkout, not at the start.
UPDATE customers SET step = 'ready' WHERE step IN ('name', 'phone');
ALTER TABLE customers DROP CONSTRAINT customers_step_check;
ALTER TABLE customers ADD CONSTRAINT customers_step_check CHECK (step IN ('language', 'terms', 'ready'));

-- +goose Down
ALTER TABLE customers DROP CONSTRAINT customers_step_check;
ALTER TABLE customers ADD CONSTRAINT customers_step_check CHECK (step IN ('language', 'terms', 'name', 'phone', 'ready'));
