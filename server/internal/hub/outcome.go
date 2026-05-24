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

// ExtractHoldTicks is how long a player must stand in an open extraction zone
// to extract: ~3 seconds at the 64Hz tick rate.
const ExtractHoldTicks = 192

// TickExtraction advances per-player extraction state by one tick. A player who
// stands continuously in an open zone for ExtractHoldTicks extracts; stepping
// out resets the hold. Death resolves immediately. This is the live path
// (called every server tick); UpdateOutcomes remains the immediate evaluator
// used by tests.
func (h *Hub) TickExtraction() {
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
			h.extractHold[slot] = 0
			continue
		}
		inOpenZone := false
		for _, z := range zones {
			if z.IsOpen(w.Tick) && z.Contains(p.PosX, p.PosY) {
				inOpenZone = true
				break
			}
		}
		if inOpenZone {
			h.extractHold[slot]++
			if h.extractHold[slot] >= ExtractHoldTicks {
				h.outcomes[slot] = Extracted
			}
		} else {
			h.extractHold[slot] = 0
		}
	}
}

// ExtractionStatusOf reports a client's extraction progress as a 0..255 byte
// (fraction of the hold complete) and whether they have fully extracted.
func (h *Hub) ExtractionStatusOf(c *Client) (progress uint8, done bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.outcomes[c.Slot] == Extracted {
		return 255, true
	}
	held := h.extractHold[c.Slot]
	if held <= 0 {
		return 0, false
	}
	if held >= ExtractHoldTicks {
		return 255, false
	}
	return uint8(held * 255 / ExtractHoldTicks), false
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
