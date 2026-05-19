package delta

import (
	"github.com/NeilP211/exfil/server/internal/protocol"
	"github.com/NeilP211/exfil/server/internal/sim"
)

const emptyBaseline uint32 = 0xFFFFFFFF

// maxSentWindow bounds how many recently-sent worlds are retained as candidate
// baselines. It caps Encoder memory even if a client never acks — a slow or
// misbehaving connection must not be able to grow the map without bound.
const maxSentWindow uint32 = 256

// Encoder produces delta snapshots for one connection. It remembers the worlds
// it has sent so that, once the client acks a tick, that world becomes the
// delta baseline.
type Encoder struct {
	baseline     sim.WorldState
	baselineTick uint32
	sent         map[uint32]sim.WorldState
}

func NewEncoder() *Encoder {
	return &Encoder{
		baseline:     sim.NewWorld(),
		baselineTick: emptyBaseline,
		sent:         make(map[uint32]sim.WorldState),
	}
}

// Encode produces a delta for `world` against the current baseline and
// remembers `world` so a later Ack can promote it to the baseline.
func (e *Encoder) Encode(world *sim.WorldState, ackSeq uint32) protocol.DeltaSnapshot {
	d := Diff(&e.baseline, world, e.baselineTick)
	d.AckSeq = ackSeq
	e.sent[world.Tick] = *world
	// Bound memory: drop worlds too old to plausibly become a baseline,
	// regardless of whether the client has been acking.
	if world.Tick > maxSentWindow {
		cutoff := world.Tick - maxSentWindow
		for tk := range e.sent {
			if tk <= cutoff {
				delete(e.sent, tk)
			}
		}
	}
	return d
}

// Ack promotes the world the client confirmed receiving to the new baseline
// and discards now-obsolete remembered worlds.
func (e *Encoder) Ack(tick uint32) {
	w, ok := e.sent[tick]
	if !ok {
		return
	}
	e.baseline = w
	e.baselineTick = tick
	for tk := range e.sent {
		if tk <= tick {
			delete(e.sent, tk)
		}
	}
}
