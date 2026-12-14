.PHONY: run test test-race vet fmt-check check db-up db-down db-logs db-status compose-check

run:
	go run ./cmd/linkspan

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
