.PHONY: run test test-race vet fmt-check check db-up db-down db-logs db-status compose-check migrate-create migrate-validate migrate-up migrate-status migrate-down

GOOSE_VERSION ?= v3.30.2
GOOSE = go run github.com/pressly/goose/v3/cmd/goose@$(GOOSE_VERSION)
MIGRATIONS_DIR = migrations/postgres

run:
	@test -f .env || (echo "Copy .env.example to .env and configure LINKSPAN_DATABASE_URL first."; exit 1)
	@set -a; . ./.env; set +a; go run ./cmd/linkspan

test:
	go test ./...

test-race:
	go test -race ./...

vet:
	go vet ./...

fmt-check:
	@test -z "$$(gofmt -l .)" || (gofmt -l .; exit 1)

check: fmt-check vet test

compose-check:
	LINKSPAN_POSTGRES_PASSWORD=ci-validation-password docker compose config --quiet

db-up:
	docker compose up -d postgres

db-down:
	docker compose stop postgres

db-logs:
	docker compose logs -f postgres

db-status:
	docker compose ps postgres

migrate-create:
	@test -n "$(name)" || (echo "Usage: make migrate-create name=describe_change"; exit 1)
	$(GOOSE) -dir $(MIGRATIONS_DIR) -s create $(name) sql

migrate-validate:
	$(GOOSE) -dir $(MIGRATIONS_DIR) validate

migrate-up:
	@test -f .env || (echo "Copy .env.example to .env first."; exit 1)
	@set -a; . ./.env; set +a; test -n "$$LINKSPAN_DATABASE_URL" || (echo "LINKSPAN_DATABASE_URL is required in .env"; exit 1); $(GOOSE) -dir $(MIGRATIONS_DIR) postgres "$$LINKSPAN_DATABASE_URL" up

migrate-status:
	@test -f .env || (echo "Copy .env.example to .env first."; exit 1)
	@set -a; . ./.env; set +a; test -n "$$LINKSPAN_DATABASE_URL" || (echo "LINKSPAN_DATABASE_URL is required in .env"; exit 1); $(GOOSE) -dir $(MIGRATIONS_DIR) postgres "$$LINKSPAN_DATABASE_URL" status

migrate-down:
	@test -f .env || (echo "Copy .env.example to .env first."; exit 1)
	@set -a; . ./.env; set +a; test -n "$$LINKSPAN_DATABASE_URL" || (echo "LINKSPAN_DATABASE_URL is required in .env"; exit 1); $(GOOSE) -dir $(MIGRATIONS_DIR) postgres "$$LINKSPAN_DATABASE_URL" down
