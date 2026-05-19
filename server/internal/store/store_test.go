package store

import (
	"context"
	"os"
	"testing"
	"time"
)

// testStore opens a Store against the test database, skipping the test if the
// database is unreachable. Each caller gets a freshly migrated, empty schema.
func testStore(t *testing.T) *Store {
	t.Helper()
	url := os.Getenv("EXFIL_DATABASE_URL")
	if url == "" {
		url = "postgres://exfil:exfil@localhost:5432/exfil?sslmode=disable"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	s, err := Open(ctx, url)
	if err != nil {
		t.Skipf("postgres unavailable, skipping: %v", err)
	}
	t.Cleanup(s.Close)
	if err := s.truncateForTest(ctx); err != nil {
		t.Fatalf("truncate: %v", err)
	}
	return s
}

func TestOpenAppliesMigrations(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	// item_catalog is seeded by the migration.
	var n int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM item_catalog`).Scan(&n); err != nil {
		t.Fatalf("query item_catalog: %v", err)
	}
	if n != 3 {
		t.Fatalf("want 3 catalog items, got %d", n)
	}
}
