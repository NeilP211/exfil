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

func TestExtractionRequiresHold(t *testing.T) {
	h := NewHub(game.NewLoop())
	c, _ := h.Join()
	z := gamemap.ExtractionZones()[1] // south, open from tick 0
	cx := (int32(z.MinX) + int32(z.MaxX)) / 2 >> 16
	cy := (int32(z.MinY) + int32(z.MaxY)) / 2 >> 16
	h.Loop().SetPosForTest(c.Slot, cx, cy)

	// A single tick in the zone starts progress but does not complete.
	h.TickExtraction()
	if _, done := h.ExtractionStatusOf(c); done {
		t.Fatal("extraction must not complete after a single tick")
	}
	if h.OutcomeOf(c) != InProgress {
		t.Fatal("should still be in progress mid-hold")
	}

	// Holding the full duration extracts.
	for i := 0; i < ExtractHoldTicks; i++ {
		h.TickExtraction()
	}
	if _, done := h.ExtractionStatusOf(c); !done {
		t.Fatal("extraction should complete after the full hold")
	}
	if h.OutcomeOf(c) != Extracted {
		t.Fatalf("outcome should be Extracted, got %v", h.OutcomeOf(c))
	}
}

func TestExtractionResetsWhenLeavingZone(t *testing.T) {
	h := NewHub(game.NewLoop())
	c, _ := h.Join()
	z := gamemap.ExtractionZones()[1]
	cx := (int32(z.MinX) + int32(z.MaxX)) / 2 >> 16
	cy := (int32(z.MinY) + int32(z.MaxY)) / 2 >> 16
	h.Loop().SetPosForTest(c.Slot, cx, cy)
	for i := 0; i < 50; i++ {
		h.TickExtraction()
	}
	if p, _ := h.ExtractionStatusOf(c); p == 0 {
		t.Fatal("progress should have accumulated while in the zone")
	}
	// Step out to the (clear) arena centre: progress resets.
	h.Loop().SetPosForTest(c.Slot, 100, 100)
	h.TickExtraction()
	if p, _ := h.ExtractionStatusOf(c); p != 0 {
		t.Fatalf("leaving the zone should reset progress, got %d", p)
	}
}

func TestJoinResetsStaleOutcome(t *testing.T) {
	h := NewHub(game.NewLoop())
	c, _ := h.Join()
	h.SetOutcomeForTest(c.Slot, Extracted)
	h.Leave(c)
	c2, _ := h.Join() // reuses the freed slot
	if h.OutcomeOf(c2) != InProgress {
		t.Fatalf("a reused slot must start a fresh raid (InProgress), got %v", h.OutcomeOf(c2))
	}
	if p, done := h.ExtractionStatusOf(c2); done || p != 0 {
		t.Fatalf("a reused slot must start with no extraction progress (got progress=%d done=%v)", p, done)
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
