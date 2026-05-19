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
