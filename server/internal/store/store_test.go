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

func TestStashRoundTrip(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()

	if items, err := s.LoadStash(ctx, "neil"); err != nil || len(items) != 0 {
		t.Fatalf("fresh stash should be empty: items=%v err=%v", items, err)
	}
	if err := s.AddToStash(ctx, "neil", []int16{1, 3, 3}); err != nil {
		t.Fatalf("add: %v", err)
	}
	items, err := s.LoadStash(ctx, "neil")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(items) != 3 {
		t.Fatalf("want 3 stashed items, got %d (%v)", len(items), items)
	}
}

func TestStashIsPerPlayer(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	if err := s.AddToStash(ctx, "alice", []int16{1}); err != nil {
		t.Fatalf("add: %v", err)
	}
	bob, err := s.LoadStash(ctx, "bob")
	if err != nil || len(bob) != 0 {
		t.Fatalf("bob's stash must be unaffected by alice: %v err=%v", bob, err)
	}
}

func TestStashSurvivesReopen(t *testing.T) {
	// Persistence must survive a server restart: write, close, reopen, read.
	s := testStore(t)
	ctx := context.Background()
	if err := s.AddToStash(ctx, "carol", []int16{2, 2}); err != nil {
		t.Fatalf("add: %v", err)
	}
	url := os.Getenv("EXFIL_DATABASE_URL")
	if url == "" {
		url = "postgres://exfil:exfil@localhost:5432/exfil?sslmode=disable"
	}
	s.Close() // simulate a server restart
	reopened, err := Open(ctx, url)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer reopened.Close()
	items, err := reopened.LoadStash(ctx, "carol")
	if err != nil || len(items) != 2 {
		t.Fatalf("stash did not survive reopen: items=%v err=%v", items, err)
	}
}

func TestTelemetryRoundTrip(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	if err := s.RecordTelemetry(ctx, "peekers_advantage_ms", 137.5, "interp=6"); err != nil {
		t.Fatalf("record: %v", err)
	}
	if err := s.RecordTelemetry(ctx, "peekers_advantage_ms", 112.0, "interp=4"); err != nil {
		t.Fatalf("record: %v", err)
	}
	points, err := s.LoadTelemetry(ctx, "peekers_advantage_ms")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(points) != 2 {
		t.Fatalf("want 2 telemetry points, got %d", len(points))
	}
}

func TestRecordMatch(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	start := time.Now().Add(-10 * time.Minute)
	end := time.Now()
	results := []MatchResult{
		{PlayerID: "alice", Outcome: "extracted", ItemsExtracted: 4},
		{PlayerID: "bob", Outcome: "died", ItemsExtracted: 0},
	}
	matchID, err := s.RecordMatch(ctx, start, end, results)
	if err != nil {
		t.Fatalf("record: %v", err)
	}
	if matchID <= 0 {
		t.Fatalf("expected a positive match id, got %d", matchID)
	}
	var n int
	if err := s.pool.QueryRow(ctx,
		`SELECT count(*) FROM match_result WHERE match_id=$1`, matchID).Scan(&n); err != nil {
		t.Fatalf("count results: %v", err)
	}
	if n != 2 {
		t.Fatalf("want 2 recorded results, got %d", n)
	}
}
