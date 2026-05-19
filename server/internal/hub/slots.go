// Package hub wires WebSocket connections to the authoritative game loop.
package hub

import "github.com/NeilP211/exfil/server/internal/sim"

// Slots hands out distinct player slots 0..MaxPlayers-1.
type Slots struct{ used [sim.MaxPlayers]bool }

func NewSlots() *Slots { return &Slots{} }

// Acquire returns the lowest free slot, or ok=false if the game is full.
func (s *Slots) Acquire() (int, bool) {
	for i := 0; i < sim.MaxPlayers; i++ {
		if !s.used[i] {
			s.used[i] = true
			return i, true
		}
	}
	return 0, false
}

// Release frees a slot for reuse.
func (s *Slots) Release(slot int) { s.used[slot] = false }
