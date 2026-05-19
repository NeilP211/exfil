// Package delta computes and applies delta-compressed world snapshots.
package delta

import (
	"github.com/NeilP211/exfil/server/internal/protocol"
	"github.com/NeilP211/exfil/server/internal/sim"
)

func snapPlayer(slot int, p sim.PlayerState) protocol.SnapPlayer {
	return protocol.SnapPlayer{
		Slot:   uint8(slot),
		PosX:   int32(p.PosX),
		PosY:   int32(p.PosY),
		Health: p.Health,
	}
}

// Diff produces a DeltaSnapshot that turns `base` into `cur`. `baselineTick`
// is recorded in the delta so the client can confirm it has the right base.
func Diff(base, cur *sim.WorldState, baselineTick uint32) protocol.DeltaSnapshot {
	d := protocol.DeltaSnapshot{
		Tick:         cur.Tick,
		BaselineTick: baselineTick,
	}
	for slot := 0; slot < sim.MaxPlayers; slot++ {
		b := base.Players[slot]
		c := cur.Players[slot]
		switch {
		case c.Occupied && (!b.Occupied || b != c):
			d.Changed = append(d.Changed, snapPlayer(slot, c))
		case b.Occupied && !c.Occupied:
			d.Removed = append(d.Removed, uint8(slot))
		}
	}
	return d
}

// Apply reconstructs a full world by applying a delta to a baseline world.
func Apply(base *sim.WorldState, d protocol.DeltaSnapshot) sim.WorldState {
	w := *base
	w.Tick = d.Tick
	for _, p := range d.Changed {
		w.Players[p.Slot] = sim.PlayerState{
			Occupied: true,
			PosX:     sim.FixedFromWire(p.PosX),
			PosY:     sim.FixedFromWire(p.PosY),
			Health:   p.Health,
		}
	}
	for _, slot := range d.Removed {
		w.Players[slot] = sim.PlayerState{}
	}
	return w
}
