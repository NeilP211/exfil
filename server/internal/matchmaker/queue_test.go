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
