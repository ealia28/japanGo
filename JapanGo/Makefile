.PHONY: db-up db-down test run

db-up:
	docker compose up -d --wait db

db-down:
	docker compose down

test: db-up
	go test ./...

run: db-up
	set -a && . ./.env && set +a && go run ./cmd/japango
