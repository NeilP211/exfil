// Package interest decides which players a given viewer may receive, so each
// client only gets state for entities within its vision or audio range.
package interest

import "github.com/NeilP211/exfil/server/internal/sim"

// InterestRadius is the distance (whole units) within which another player is
// included in a viewer's snapshot. It covers vision plus a wider audio margin.
const InterestRadius = 35

// Visible returns, for each slot, whether it is within the viewer's interest
// radius. The viewer is always visible to itself. Unoccupied slots are false.
func Visible(w *sim.WorldState, viewer int) [sim.MaxPlayers]bool {
	var out [sim.MaxPlayers]bool
	v := w.Players[viewer]
	if !v.Occupied {
		return out
	}
	out[viewer] = true
	r2 := int64(InterestRadius) * int64(InterestRadius)
	for slot := 0; slot < sim.MaxPlayers; slot++ {
		if slot == viewer || !w.Players[slot].Occupied {
			continue
		}
		p := w.Players[slot]
		dx := int64(v.PosX.ToInt() - p.PosX.ToInt())
		dy := int64(v.PosY.ToInt() - p.PosY.ToInt())
		if dx*dx+dy*dy <= r2 {
			out[slot] = true
		}
	}
	return out
}
