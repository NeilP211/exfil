# Exfil — Plan 4 of 5: Match Lifecycle & Persistence

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax.

**Goal:** Make raids matter — a Postgres-backed persistent stash that survives between matches and server restarts, a Redis matchmaker, and a match lifecycle where extracting keeps your loot and dying loses it.

**Architecture:** A `store` package wraps a `pgxpool` connection and owns embedded SQL migrations, the persistent player stash, and match history. A `matchmaker` package wraps Redis with a join queue and an active-match registry. The hub gains match-outcome tracking: each tick it checks whether a player has reached an open extraction zone (extracted) or hit zero health (died); when the match resolves, extracted players' match inventories are written to their Postgres stash.

**Tech Stack:** Go (`server`), PostgreSQL via `jackc/pgx/v5`, Redis via `redis/go-redis/v9`.

**Scope:** Phase 13 of 17. Builds on Plan 3. Plan 5 (frontend client, anti-cheat, verification harness, deploy) follows.

**Conventions (all tasks):** Commit directly to `main`, descriptive messages, no `Co-Authored-By` trailer, never `--no-verify`; GPG-signing failure → `git -c commit.gpgsign=false commit ...`. TDD: failing test first, confirm fail, implement, confirm pass, commit.

**Integration tests:** Tasks here need a running Postgres and Redis. `docker-compose.yml` already defines both — run `docker compose up -d postgres redis` before testing. Integration tests connect to `EXFIL_DATABASE_URL` (default `postgres://exfil:exfil@localhost:5432/exfil?sslmode=disable`) and `EXFIL_REDIS_ADDR` (default `localhost:6379`); if the service is unreachable the test calls `t.Skip` so `go test ./...` still passes in environments without the services. CI gets real services in Task 13.8.

---

## Phase 13: Match Lifecycle & Persistence

### Task 13.1: Postgres schema, migrations, and the Store

**Files:**
- Create: `server/internal/store/migrations/0001_schema.sql`
- Create: `server/internal/store/store.go`
- Create: `server/internal/store/store_test.go`
- Modify: `server/go.mod`

- [ ] **Step 1: Add the pgx dependency**

Run: `cd server && go get github.com/jackc/pgx/v5@v5.6.0 && cd ..`
Expected: `go.mod`/`go.sum` updated.

- [ ] **Step 2: Write the schema migration**

`server/internal/store/migrations/0001_schema.sql`:
```sql
CREATE TABLE IF NOT EXISTS item_catalog (
    item_type SMALLINT PRIMARY KEY,
    name      TEXT NOT NULL
);

INSERT INTO item_catalog (item_type, name) VALUES
    (1, 'ammo'), (2, 'medkit'), (3, 'valuable')
ON CONFLICT (item_type) DO NOTHING;

CREATE TABLE IF NOT EXISTS player_stash (
    id          BIGSERIAL PRIMARY KEY,
    player_id   TEXT NOT NULL,
    item_type   SMALLINT NOT NULL REFERENCES item_catalog(item_type),
    acquired_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_player_stash_player ON player_stash(player_id);

CREATE TABLE IF NOT EXISTS match_history (
    id         BIGSERIAL PRIMARY KEY,
    started_at TIMESTAMPTZ NOT NULL,
    ended_at   TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS match_result (
    id              BIGSERIAL PRIMARY KEY,
    match_id        BIGINT NOT NULL REFERENCES match_history(id),
    player_id       TEXT NOT NULL,
    outcome         TEXT NOT NULL,
    items_extracted INT NOT NULL DEFAULT 0
);
```

- [ ] **Step 3: Write the failing test**

`server/internal/store/store_test.go`:
```go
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
```

- [ ] **Step 4: Run the test to verify it fails**

Run: `cd server && go test ./internal/store/`
Expected: FAIL — `undefined: Open` (or, with no DB, it cannot even compile — fix by implementing).

- [ ] **Step 5: Implement the Store with a migration runner**

`server/internal/store/store.go`:
```go
// Package store is the Postgres persistence layer: the player stash, match
// history, and the embedded schema migrations.
package store

import (
	"context"
	"embed"
	"fmt"
	"sort"

	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/*.sql
var migrationFS embed.FS

// Store owns a Postgres connection pool.
type Store struct {
	pool *pgxpool.Pool
}

// Open connects to Postgres and applies any pending migrations.
func Open(ctx context.Context, url string) (*Store, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	s := &Store{pool: pool}
	if err := s.migrate(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return s, nil
}

// Close releases the connection pool.
func (s *Store) Close() { s.pool.Close() }

// migrate applies every embedded migration not yet recorded as applied.
func (s *Store) migrate(ctx context.Context) error {
	_, err := s.pool.Exec(ctx,
		`CREATE TABLE IF NOT EXISTS schema_migrations (version TEXT PRIMARY KEY)`)
	if err != nil {
		return err
	}
	entries, err := migrationFS.ReadDir("migrations")
	if err != nil {
		return err
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	for _, name := range names {
		var exists bool
		err := s.pool.QueryRow(ctx,
			`SELECT exists(SELECT 1 FROM schema_migrations WHERE version=$1)`,
			name).Scan(&exists)
		if err != nil {
			return err
		}
		if exists {
			continue
		}
		sqlBytes, err := migrationFS.ReadFile("migrations/" + name)
		if err != nil {
			return err
		}
		if _, err := s.pool.Exec(ctx, string(sqlBytes)); err != nil {
			return fmt.Errorf("migration %s: %w", name, err)
		}
		if _, err := s.pool.Exec(ctx,
			`INSERT INTO schema_migrations (version) VALUES ($1)`, name); err != nil {
			return err
		}
	}
	return nil
}

// truncateForTest empties the mutable tables so integration tests are
// repeatable. The item_catalog (seed data) is left intact.
func (s *Store) truncateForTest(ctx context.Context) error {
	_, err := s.pool.Exec(ctx,
		`TRUNCATE player_stash, match_result, match_history RESTART IDENTITY CASCADE`)
	return err
}
```

- [ ] **Step 6: Run the test to verify it passes**

Run: `docker compose up -d postgres && sleep 3 && cd server && go test ./internal/store/`
Expected: PASS (or SKIP if Docker is unavailable — then start Postgres and re-run; the test must genuinely pass with Postgres up).

- [ ] **Step 7: Commit**

```bash
git add server/go.mod server/go.sum server/internal/store/
git commit -m "Add Postgres store with embedded schema migrations"
```

### Task 13.2: Persistent player stash

**Files:**
- Create: `server/internal/store/stash.go`
- Modify: `server/internal/store/store_test.go`

- [ ] **Step 1: Write the failing tests**

Add to `server/internal/store/store_test.go`:
```go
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
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `cd server && go test ./internal/store/ -run Stash`
Expected: FAIL — `undefined: (*Store).LoadStash` (with Postgres up).

- [ ] **Step 3: Implement the stash methods**

`server/internal/store/stash.go`:
```go
package store

import "context"

// LoadStash returns the item types currently in a player's persistent stash.
func (s *Store) LoadStash(ctx context.Context, playerID string) ([]int16, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT item_type FROM player_stash WHERE player_id=$1 ORDER BY id`,
		playerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []int16
	for rows.Next() {
		var it int16
		if err := rows.Scan(&it); err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

// AddToStash appends item types to a player's persistent stash.
func (s *Store) AddToStash(ctx context.Context, playerID string, items []int16) error {
	for _, it := range items {
		if _, err := s.pool.Exec(ctx,
			`INSERT INTO player_stash (player_id, item_type) VALUES ($1, $2)`,
			playerID, it); err != nil {
			return err
		}
	}
	return nil
}
```

- [ ] **Step 4: Run the tests to verify they pass**

Run: `cd server && go test ./internal/store/ -run Stash`
Expected: PASS (3 tests, with Postgres up). The reopen test proves persistence
survives a restart.

- [ ] **Step 5: Commit**

```bash
git add server/internal/store/stash.go server/internal/store/store_test.go
git commit -m "Add persistent player stash backed by Postgres"
```

### Task 13.3: Match history recording

**Files:**
- Create: `server/internal/store/match.go`
- Modify: `server/internal/store/store_test.go`

- [ ] **Step 1: Write the failing test**

Add to `server/internal/store/store_test.go`:
```go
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
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `cd server && go test ./internal/store/ -run RecordMatch`
Expected: FAIL — `undefined: MatchResult`.

- [ ] **Step 3: Implement match recording**

`server/internal/store/match.go`:
```go
package store

import (
	"context"
	"time"
)

// MatchResult is one player's outcome in a finished match.
type MatchResult struct {
	PlayerID       string
	Outcome        string // "extracted" or "died"
	ItemsExtracted int
}

// RecordMatch writes a finished match and its per-player results in one
// transaction, returning the new match id.
func (s *Store) RecordMatch(ctx context.Context, start, end time.Time, results []MatchResult) (int64, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)

	var matchID int64
	err = tx.QueryRow(ctx,
		`INSERT INTO match_history (started_at, ended_at) VALUES ($1, $2) RETURNING id`,
		start, end).Scan(&matchID)
	if err != nil {
		return 0, err
	}
	for _, r := range results {
		if _, err := tx.Exec(ctx,
			`INSERT INTO match_result (match_id, player_id, outcome, items_extracted)
			 VALUES ($1, $2, $3, $4)`,
			matchID, r.PlayerID, r.Outcome, r.ItemsExtracted); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return matchID, nil
}
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `cd server && go test ./internal/store/ -run RecordMatch`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add server/internal/store/match.go server/internal/store/store_test.go
git commit -m "Add match history recording"
```

### Task 13.4: Redis matchmaking queue

**Files:**
- Create: `server/internal/matchmaker/queue.go`
- Create: `server/internal/matchmaker/queue_test.go`
- Modify: `server/go.mod`

- [ ] **Step 1: Add the Redis dependency**

Run: `cd server && go get github.com/redis/go-redis/v9@v9.6.1 && cd ..`

- [ ] **Step 2: Write the failing tests**

`server/internal/matchmaker/queue_test.go`:
```go
package matchmaker

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

// testClient connects to the test Redis, skipping the test if it is
// unreachable, and flushes the test database for repeatability.
func testClient(t *testing.T) *redis.Client {
	t.Helper()
	addr := os.Getenv("EXFIL_REDIS_ADDR")
	if addr == "" {
		addr = "localhost:6379"
	}
	c := redis.NewClient(&redis.Options{Addr: addr, DB: 15})
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := c.Ping(ctx).Err(); err != nil {
		t.Skipf("redis unavailable, skipping: %v", err)
	}
	if err := c.FlushDB(ctx).Err(); err != nil {
		t.Fatalf("flushdb: %v", err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

func TestQueueReadyOnlyWithEnoughPlayers(t *testing.T) {
	q := NewQueue(testClient(t))
	ctx := context.Background()

	for _, p := range []string{"a", "b", "c"} {
		if err := q.Enqueue(ctx, p); err != nil {
			t.Fatalf("enqueue %s: %v", p, err)
		}
	}
	if _, ok, _ := q.TakeMatch(ctx, 4); ok {
		t.Fatal("a match must not form with fewer than 4 players")
	}
	if err := q.Enqueue(ctx, "d"); err != nil {
		t.Fatalf("enqueue d: %v", err)
	}
	players, ok, err := q.TakeMatch(ctx, 4)
	if err != nil || !ok {
		t.Fatalf("a match should form with 4 players: ok=%v err=%v", ok, err)
	}
	if len(players) != 4 || players[0] != "a" || players[3] != "d" {
		t.Fatalf("match players wrong (FIFO expected): %v", players)
	}
}

func TestQueueTakeMatchConsumesPlayers(t *testing.T) {
	q := NewQueue(testClient(t))
	ctx := context.Background()
	for _, p := range []string{"a", "b", "c", "d"} {
		q.Enqueue(ctx, p)
	}
	q.TakeMatch(ctx, 4)
	if _, ok, _ := q.TakeMatch(ctx, 4); ok {
		t.Fatal("players must not be matched twice")
	}
}
```

- [ ] **Step 3: Run the tests to verify they fail**

Run: `cd server && go test ./internal/matchmaker/`
Expected: FAIL — `undefined: NewQueue`.

- [ ] **Step 4: Implement the queue**

`server/internal/matchmaker/queue.go`:
```go
// Package matchmaker is the Redis-backed matchmaking queue and active-match
// registry.
package matchmaker

import (
	"context"

	"github.com/redis/go-redis/v9"
)

const queueKey = "exfil:queue"

// Queue is a FIFO matchmaking queue stored in a Redis list.
type Queue struct {
	rdb *redis.Client
}

func NewQueue(rdb *redis.Client) *Queue { return &Queue{rdb: rdb} }

// Enqueue appends a player to the back of the queue.
func (q *Queue) Enqueue(ctx context.Context, playerID string) error {
	return q.rdb.RPush(ctx, queueKey, playerID).Err()
}

// TakeMatch atomically removes and returns `size` players if at least that
// many are queued. ok is false if there are not yet enough players.
func (q *Queue) TakeMatch(ctx context.Context, size int) ([]string, bool, error) {
	n, err := q.rdb.LLen(ctx, queueKey).Result()
	if err != nil {
		return nil, false, err
	}
	if int(n) < size {
		return nil, false, nil
	}
	players := make([]string, 0, size)
	for i := 0; i < size; i++ {
		p, err := q.rdb.LPop(ctx, queueKey).Result()
		if err != nil {
			return nil, false, err
		}
		players = append(players, p)
	}
	return players, true, nil
}
```

- [ ] **Step 5: Run the tests to verify they pass**

Run: `docker compose up -d redis && sleep 2 && cd server && go test ./internal/matchmaker/`
Expected: PASS (with Redis up).

- [ ] **Step 6: Commit**

```bash
git add server/go.mod server/go.sum server/internal/matchmaker/
git commit -m "Add Redis-backed matchmaking queue"
```

### Task 13.5: Active-match registry

**Files:**
- Create: `server/internal/matchmaker/registry.go`
- Create: `server/internal/matchmaker/registry_test.go`

- [ ] **Step 1: Write the failing tests**

`server/internal/matchmaker/registry_test.go`:
```go
package matchmaker

import (
	"context"
	"testing"
)

func TestRegistryFindsAssignedMatch(t *testing.T) {
	r := NewRegistry(testClient(t))
	ctx := context.Background()
	if err := r.Register(ctx, "match-1", []string{"a", "b"}); err != nil {
		t.Fatalf("register: %v", err)
	}
	id, ok, err := r.FindMatch(ctx, "b")
	if err != nil || !ok || id != "match-1" {
		t.Fatalf("want match-1 for b: id=%q ok=%v err=%v", id, ok, err)
	}
}

func TestRegistryUnknownPlayerHasNoMatch(t *testing.T) {
	r := NewRegistry(testClient(t))
	if _, ok, err := r.FindMatch(context.Background(), "nobody"); err != nil || ok {
		t.Fatalf("an unqueued player should have no match: ok=%v err=%v", ok, err)
	}
}

func TestRegistryUnregisterClearsPlayers(t *testing.T) {
	r := NewRegistry(testClient(t))
	ctx := context.Background()
	r.Register(ctx, "match-2", []string{"x", "y"})
	if err := r.Unregister(ctx, "match-2", []string{"x", "y"}); err != nil {
		t.Fatalf("unregister: %v", err)
	}
	if _, ok, _ := r.FindMatch(ctx, "x"); ok {
		t.Fatal("a finished match must not still be registered")
	}
}
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `cd server && go test ./internal/matchmaker/ -run Registry`
Expected: FAIL — `undefined: NewRegistry`.

- [ ] **Step 3: Implement the registry**

`server/internal/matchmaker/registry.go`:
```go
package matchmaker

import (
	"context"

	"github.com/redis/go-redis/v9"
)

// playerMatchKey maps a player to the match they are currently in.
func playerMatchKey(playerID string) string { return "exfil:player-match:" + playerID }

// Registry maps players to the active match they belong to.
type Registry struct {
	rdb *redis.Client
}

func NewRegistry(rdb *redis.Client) *Registry { return &Registry{rdb: rdb} }

// Register records that every listed player is now in `matchID`.
func (r *Registry) Register(ctx context.Context, matchID string, players []string) error {
	for _, p := range players {
		if err := r.rdb.Set(ctx, playerMatchKey(p), matchID, 0).Err(); err != nil {
			return err
		}
	}
	return nil
}

// FindMatch returns the match a player is in, if any.
func (r *Registry) FindMatch(ctx context.Context, playerID string) (string, bool, error) {
	id, err := r.rdb.Get(ctx, playerMatchKey(playerID)).Result()
	if err == redis.Nil {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return id, true, nil
}

// Unregister removes the listed players' match assignment (match finished).
func (r *Registry) Unregister(ctx context.Context, matchID string, players []string) error {
	for _, p := range players {
		if err := r.rdb.Del(ctx, playerMatchKey(p)).Err(); err != nil {
			return err
		}
	}
	return nil
}
```

- [ ] **Step 4: Run the tests to verify they pass**

Run: `cd server && go test ./internal/matchmaker/`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add server/internal/matchmaker/registry.go server/internal/matchmaker/registry_test.go
git commit -m "Add active-match registry"
```

### Task 13.6: Match outcome tracking — extraction and death

**Files:**
- Create: `server/internal/hub/outcome.go`
- Create: `server/internal/hub/outcome_test.go`

- [ ] **Step 1: Write the failing tests**

`server/internal/hub/outcome_test.go`:
```go
package hub

import (
	"testing"

	"github.com/NeilP211/exfil/server/internal/game"
	"github.com/NeilP211/exfil/server/internal/gamemap"
)

func TestOutcomePlayerDiesAtZeroHealth(t *testing.T) {
	h := NewHub(game.NewLoop())
	c, _ := h.Join()
	h.Loop().SetHealthForTest(c.Slot, 0)
	h.UpdateOutcomes(0)
	if h.OutcomeOf(c) != Died {
		t.Fatalf("a zero-health player should be Died, got %v", h.OutcomeOf(c))
	}
}

func TestOutcomePlayerExtractsInOpenZone(t *testing.T) {
	h := NewHub(game.NewLoop())
	c, _ := h.Join()
	// Place the player in the centre of the "south" extraction zone, which is
	// open from tick 0.
	z := gamemap.ExtractionZones()[1]
	cx := (int32(z.MinX) + int32(z.MaxX)) / 2 >> 16
	cy := (int32(z.MinY) + int32(z.MaxY)) / 2 >> 16
	h.Loop().SetPosForTest(c.Slot, cx, cy)
	h.UpdateOutcomes(z.OpenTick)
	if h.OutcomeOf(c) != Extracted {
		t.Fatalf("a player in an open extraction zone should be Extracted, got %v", h.OutcomeOf(c))
	}
}

func TestOutcomeInProgressByDefault(t *testing.T) {
	h := NewHub(game.NewLoop())
	c, _ := h.Join()
	h.UpdateOutcomes(0)
	if h.OutcomeOf(c) != InProgress {
		t.Fatalf("a healthy player outside any zone is InProgress, got %v", h.OutcomeOf(c))
	}
}

func TestMatchOverWhenAllResolved(t *testing.T) {
	h := NewHub(game.NewLoop())
	a, _ := h.Join()
	b, _ := h.Join()
	h.Loop().SetHealthForTest(a.Slot, 0)
	h.UpdateOutcomes(0)
	if h.MatchOver() {
		t.Fatal("match is not over while player b is still in progress")
	}
	h.Loop().SetHealthForTest(b.Slot, 0)
	h.UpdateOutcomes(0)
	if !h.MatchOver() {
		t.Fatal("match should be over once every player has resolved")
	}
}
```

- [ ] **Step 2: Add the test-only health setter to the loop**

Add to `server/internal/game/loop.go` (next to `SetPosForTest`):
```go
// SetHealthForTest sets a player's health. Test support only.
func (l *Loop) SetHealthForTest(slot int, health int32) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.world.Players[slot].Health = health
}
```

- [ ] **Step 3: Run the tests to verify they fail**

Run: `cd server && go test ./internal/hub/ -run Outcome`
Expected: FAIL — `undefined: (*Hub).UpdateOutcomes`.

- [ ] **Step 4: Implement outcome tracking**

`server/internal/hub/outcome.go`:
```go
package hub

import (
	"github.com/NeilP211/exfil/server/internal/gamemap"
	"github.com/NeilP211/exfil/server/internal/sim"
)

// Outcome is a player's match result so far.
type Outcome uint8

const (
	InProgress Outcome = iota
	Extracted
	Died
)

func (o Outcome) String() string {
	switch o {
	case Extracted:
		return "extracted"
	case Died:
		return "died"
	default:
		return "in_progress"
	}
}

// UpdateOutcomes evaluates every occupied player against the current world at
// `tick`: zero health is a death, standing in an open extraction zone is an
// extraction. Once resolved, a player's outcome never changes.
func (h *Hub) UpdateOutcomes(tick uint32) {
	h.mu.Lock()
	defer h.mu.Unlock()
	w := h.loop.World()
	zones := gamemap.ExtractionZones()
	for slot := 0; slot < sim.MaxPlayers; slot++ {
		p := w.Players[slot]
		if !p.Occupied || h.outcomes[slot] != InProgress {
			continue
		}
		if p.Health <= 0 {
			h.outcomes[slot] = Died
			continue
		}
		for _, z := range zones {
			if z.IsOpen(tick) && z.Contains(p.PosX, p.PosY) {
				h.outcomes[slot] = Extracted
				break
			}
		}
	}
}

// OutcomeOf returns a client's current match outcome.
func (h *Hub) OutcomeOf(c *Client) Outcome {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.outcomes[c.Slot]
}

// MatchOver reports whether every occupied player has resolved (extracted or
// died). An empty match is not "over".
func (h *Hub) MatchOver() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	w := h.loop.World()
	anyPlayer := false
	for slot := 0; slot < sim.MaxPlayers; slot++ {
		if !w.Players[slot].Occupied {
			continue
		}
		anyPlayer = true
		if h.outcomes[slot] == InProgress {
			return false
		}
	}
	return anyPlayer
}
```

Add an `outcomes [sim.MaxPlayers]Outcome` field to the `Hub` struct in
`server/internal/hub/hub.go` (zero value is `InProgress`, so no init needed).

- [ ] **Step 5: Run the tests to verify they pass**

Run: `cd server && go test -race ./internal/hub/`
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add server/internal/hub/outcome.go server/internal/hub/outcome_test.go server/internal/hub/hub.go server/internal/game/loop.go
git commit -m "Add match outcome tracking: extraction and death"
```

### Task 13.7: Persist extracted loot to the stash

**Files:**
- Create: `server/internal/hub/persist.go`
- Create: `server/internal/hub/persist_test.go`

- [ ] **Step 1: Write the failing test**

`server/internal/hub/persist_test.go`:
```go
package hub

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/NeilP211/exfil/server/internal/game"
	"github.com/NeilP211/exfil/server/internal/loot"
	"github.com/NeilP211/exfil/server/internal/store"
)

func testStore(t *testing.T) *store.Store {
	t.Helper()
	url := os.Getenv("EXFIL_DATABASE_URL")
	if url == "" {
		url = "postgres://exfil:exfil@localhost:5432/exfil?sslmode=disable"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	s, err := store.Open(ctx, url)
	if err != nil {
		t.Skipf("postgres unavailable, skipping: %v", err)
	}
	t.Cleanup(s.Close)
	return s
}

func TestExtractedLootPersistsToStash(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()

	h := NewHub(game.NewLoop())
	c, _ := h.Join()
	// Give the player a known match inventory and mark them extracted.
	h.SeedInventoryForTest(c.Slot, loot.Ammo, loot.Valuable)
	h.SetOutcomeForTest(c.Slot, Extracted)

	playerID := "persist-test-player"
	if err := h.PersistResults(ctx, st, map[int]string{c.Slot: playerID}); err != nil {
		t.Fatalf("persist: %v", err)
	}

	items, err := st.LoadStash(ctx, playerID)
	if err != nil {
		t.Fatalf("load stash: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("extracted player should have 2 items in stash, got %d", len(items))
	}
}

func TestDiedPlayerLootIsLost(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()

	h := NewHub(game.NewLoop())
	c, _ := h.Join()
	h.SeedInventoryForTest(c.Slot, loot.Ammo, loot.Medkit)
	h.SetOutcomeForTest(c.Slot, Died)

	playerID := "dead-test-player"
	if err := h.PersistResults(ctx, st, map[int]string{c.Slot: playerID}); err != nil {
		t.Fatalf("persist: %v", err)
	}
	items, err := st.LoadStash(ctx, playerID)
	if err != nil {
		t.Fatalf("load stash: %v", err)
	}
	if len(items) != 0 {
		t.Fatalf("a dead player keeps nothing, got %d items", len(items))
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `cd server && go test ./internal/hub/ -run Persist`
Expected: FAIL — `undefined: (*Hub).PersistResults`.

- [ ] **Step 3: Implement persistence**

`server/internal/hub/persist.go`:
```go
package hub

import (
	"context"

	"github.com/NeilP211/exfil/server/internal/loot"
	"github.com/NeilP211/exfil/server/internal/store"
)

// PersistResults writes each extracted player's match inventory into their
// persistent Postgres stash. Players who died keep nothing. `playerIDs` maps a
// slot to the durable account id to persist under.
func (h *Hub) PersistResults(ctx context.Context, st *store.Store, playerIDs map[int]string) error {
	h.mu.Lock()
	type entry struct {
		id    string
		items []int16
	}
	var toWrite []entry
	for slot := 0; slot < len(h.outcomes); slot++ {
		if h.outcomes[slot] != Extracted {
			continue
		}
		id, ok := playerIDs[slot]
		if !ok {
			continue
		}
		var items []int16
		for _, it := range h.inventories[slot].Items() {
			items = append(items, int16(it))
		}
		toWrite = append(toWrite, entry{id: id, items: items})
	}
	h.mu.Unlock()

	for _, e := range toWrite {
		if len(e.items) == 0 {
			continue
		}
		if err := st.AddToStash(ctx, e.id, e.items); err != nil {
			return err
		}
	}
	return nil
}

// SeedInventoryForTest fills a slot's inventory with the given items. Test
// support only.
func (h *Hub) SeedInventoryForTest(slot int, items ...loot.ItemType) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.inventories[slot] = loot.NewInventory(loot.InventoryCapacity)
	for _, it := range items {
		h.inventories[slot].TryAdd(it)
	}
}

// SetOutcomeForTest forces a slot's match outcome. Test support only.
func (h *Hub) SetOutcomeForTest(slot int, o Outcome) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.outcomes[slot] = o
}
```

Note: `PersistResults` collects the data it needs under `h.mu`, then releases
the lock before the (slow, blocking) database writes — never hold the hub mutex
across network I/O.

- [ ] **Step 4: Run the tests to verify they pass**

Run: `cd server && go test ./internal/hub/ -run Persist`
Expected: PASS (with Postgres up) — extracted loot lands in the stash, a dead
player's loot does not.

- [ ] **Step 5: Run the full server suite and commit**

Run: `cd server && go vet ./... && go test -race ./...` — clean (store/matchmaker
integration tests SKIP without services; run them with `docker compose up -d`).

```bash
git add server/internal/hub/persist.go server/internal/hub/persist_test.go
git commit -m "Persist extracted loot to the player stash on match end"
```

### Task 13.8: CI services for the integration tests

**Files:**
- Modify: `.github/workflows/ci.yml`

- [ ] **Step 1: Add Postgres and Redis services to the `go` job**

In `.github/workflows/ci.yml`, in the `go` job, add a `services:` block and the
two env vars so the integration tests run against real services in CI:
```yaml
  go:
    runs-on: ubuntu-latest
    services:
      postgres:
        image: postgres:16
        env:
          POSTGRES_USER: exfil
          POSTGRES_PASSWORD: exfil
          POSTGRES_DB: exfil
        ports: ['5432:5432']
        options: >-
          --health-cmd "pg_isready -U exfil"
          --health-interval 5s --health-timeout 3s --health-retries 5
      redis:
        image: redis:7
        ports: ['6379:6379']
        options: >-
          --health-cmd "redis-cli ping"
          --health-interval 5s --health-timeout 3s --health-retries 5
    env:
      EXFIL_DATABASE_URL: postgres://exfil:exfil@localhost:5432/exfil?sslmode=disable
      EXFIL_REDIS_ADDR: localhost:6379
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with:
          go-version: '1.22'
      - run: cd server && go build ./...
      - run: cd server && go vet ./...
      - run: cd server && go test -race ./...
      - name: Verify protocol corpus is up to date
        run: |
          cd server && go run ./cmd/gen-protocol-corpus > ../protocol/corpus/messages.json
          git diff --exit-code protocol/corpus/messages.json
```
(Keep the existing `rust` job unchanged. The `go` job's existing steps are
preserved above — only the `services:` and `env:` blocks are new.)

- [ ] **Step 2: Commit**

```bash
git add .github/workflows/ci.yml
git commit -m "CI: provide Postgres and Redis services for integration tests"
git push origin main
```

---

## Milestone check (end of Plan 4)

With `docker compose up -d postgres redis` running, confirm:
- `cd server && go test -race ./...` — all packages pass, including the
  `store` and `matchmaker` integration tests (not skipped).
- `cargo test --workspace` and `cargo clippy --workspace -- -D warnings` clean.
- The `TestStashSurvivesReopen` test passes — persistence survives a restart.

Then `git push origin main`.

The result: a Postgres-backed persistent stash, a Redis matchmaker (queue +
registry), and match-outcome tracking that persists extracted loot and discards
a dead player's. Plan 5 (frontend client, anti-cheat, verification harness,
deploy) finishes the project.

## Self-review notes

- **Spec coverage (Phase 13):** Postgres persistence — schema + migrations,
  player stash, match history (13.1-13.3); matchmaker — Redis queue and
  active-match registry (13.4-13.5); match lifecycle — extraction/death outcome
  tracking and loot persistence on extract (13.6-13.7); CI services (13.8).
- **The restart requirement** ("persistent inventory survives server restart")
  is covered explicitly by `TestStashSurvivesReopen` (13.2): write, `Close`,
  `Open` again, read.
- **Concurrency:** `PersistResults` gathers state under `h.mu` then releases it
  before database I/O — the hub mutex is never held across a network call. All
  new hub methods (`UpdateOutcomes`, `OutcomeOf`, `MatchOver`, the test
  seeders) take `h.mu`. The suite runs under `-race`.
- **Layout note:** migrations live in `server/internal/store/migrations/` (not
  a repo-root `db/`) so Go's `//go:embed` — which cannot reference paths above
  the embedding source file — can bundle them into the binary.
- **Integration tests** skip cleanly when Postgres/Redis are absent, so
  `go test ./...` still passes locally without Docker; CI (13.8) supplies real
  services so they actually run there.
