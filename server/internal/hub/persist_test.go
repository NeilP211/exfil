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
	if err := s.TruncateForTest(context.Background()); err != nil {
		t.Fatalf("truncate: %v", err)
	}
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
