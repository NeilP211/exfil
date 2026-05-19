package game

import "github.com/NeilP211/exfil/server/internal/sim"

// RingCapacity is how many recent worlds are retained for lag compensation —
// roughly one second at the 64Hz tick rate.
const RingCapacity = 64

// WorldRing is a fixed-size ring of recent world states, indexed by tick, used
// to rewind the world for lag-compensated hit validation.
type WorldRing struct {
	worlds [RingCapacity]sim.WorldState
	count  int
}

func NewWorldRing() *WorldRing { return &WorldRing{} }

// Push records a world. The oldest world is overwritten once full.
func (rb *WorldRing) Push(w sim.WorldState) {
	rb.worlds[rb.count%RingCapacity] = w
	rb.count++
}

// At returns the retained world for an exact tick.
func (rb *WorldRing) At(tick uint32) (sim.WorldState, bool) {
	start := 0
	if rb.count > RingCapacity {
		start = rb.count - RingCapacity
	}
	for i := start; i < rb.count; i++ {
		w := rb.worlds[i%RingCapacity]
		if w.Tick == tick {
			return w, true
		}
	}
	return sim.WorldState{}, false
}

// AtOrOldest returns the world for `tick`, or the oldest retained world if
// `tick` predates the buffer (the best the server can do to rewind).
func (rb *WorldRing) AtOrOldest(tick uint32) sim.WorldState {
	if w, ok := rb.At(tick); ok {
		return w
	}
	start := 0
	if rb.count > RingCapacity {
		start = rb.count - RingCapacity
	}
	return rb.worlds[start%RingCapacity]
}
