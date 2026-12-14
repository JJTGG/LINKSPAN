package database

import (
	"context"
	"testing"
)

func TestOpenRejectsInvalidDatabaseURL(t *testing.T) {
	_, err := Open(context.Background(), "not-a-postgres-url")
	if err == nil {
		t.Fatal("Open() error = nil, want parse error")
	}
}

func TestOpenConnectsToPostgres(t *testing.T) {
	databaseURL := testingDatabaseURL()
	if databaseURL == "" {
		t.Skip("LINKSPAN_TEST_DATABASE_URL is not set")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5e9)
	defer cancel()

	pool, err := Open(ctx, databaseURL)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer pool.Close()

	var result int
	if err := pool.QueryRow(ctx, "select 1").Scan(&result); err != nil {
		t.Fatalf("query PostgreSQL: %v", err)
	}
	if result != 1 {
		t.Fatalf("query result = %d, want 1", result)
	}
}

func testingDatabaseURL() string {
	return lookupEnv("LINKSPAN_TEST_DATABASE_URL")
}
