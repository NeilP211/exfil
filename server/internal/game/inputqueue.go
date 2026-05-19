// Package game holds the authoritative tick loop and per-client input queues.
package game

import "github.com/NeilP211/exfil/server/internal/sim"

// InputQueue holds the most recent input from one client. The tick loop calls
// TakeForTick once per tick; if no newer input arrived, the last one repeats.
type InputQueue struct {
	latest    sim.PlayerInput
	latestSeq uint32
	haveSeq   bool
}

func NewInputQueue() *InputQueue { return &InputQueue{} }

// Push records an input if its sequence number is newer than the last seen.
func (q *InputQueue) Push(seq uint32, in sim.PlayerInput) {
	// Treat the uint32 gap as signed: a non-positive distance means `seq`
	// is not newer than the last seen sequence (handles wrap-around).
	if q.haveSeq && int32(seq-q.latestSeq) <= 0 {
		return
	}
	q.latest = in
	q.latestSeq = seq
	q.haveSeq = true
}

// TakeForTick returns the input the tick loop should apply this tick.
func (q *InputQueue) TakeForTick() sim.PlayerInput { return q.latest }

// LatestSeq reports the highest sequence number consumed (for acks).
func (q *InputQueue) LatestSeq() uint32 { return q.latestSeq }
