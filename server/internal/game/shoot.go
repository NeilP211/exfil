package game

import (
	"github.com/NeilP211/exfil/server/internal/fixedp"
	"github.com/NeilP211/exfil/server/internal/hit"
	"github.com/NeilP211/exfil/server/internal/metrics"
	"github.com/NeilP211/exfil/server/internal/protocol"
	"github.com/NeilP211/exfil/server/internal/sim"
	"github.com/NeilP211/exfil/server/internal/weapon"
)

// lineClear reports whether the straight segment from (ox,oy) to (tx,ty) is
// free of walls — i.e. there is line of sight. It samples the segment at
// ~1-unit steps, the same method the scav AI uses before firing.
func lineClear(ox, oy, tx, ty fixedp.Fixed) bool {
	dx := tx.Sub(ox)
	dy := ty.Sub(oy)
	steps := int(fixedp.Sqrt(dx.Mul(dx).Add(dy.Mul(dy))).ToInt())
	for i := 1; i < steps; i++ {
		frac := fixedp.FromInt(int32(i)).Div(fixedp.FromInt(int32(steps)))
		if sim.PointInWall(ox.Add(dx.Mul(frac)), oy.Add(dy.Mul(frac))) {
			return false
		}
	}
	return true
}

// ResolveShot validates a shot from `shooter` against the world rewound to the
// shot's view tick (lag compensation), applies the weapon's damage to the
// targets its pellets hit, and returns the authoritative Hit for the
// most-damaged target. A single-pellet weapon resolves one ray; a shotgun fans
// several. ok is false if nothing was hit.
func (l *Loop) ResolveShot(shooter int, s protocol.Shoot) (protocol.Hit, bool) {
	past := l.RewindTo(s.ViewTick)

	l.mu.Lock()
	defer l.mu.Unlock()

	if p := past.Players[shooter]; !p.Occupied || p.Health <= 0 {
		return protocol.Hit{}, false
	}
	// Targets are rewound to the view tick, but the shot leaves from where the
	// shooter is now: the client aims from its predicted position, which the
	// live position matches once the inputs sent before the shot are applied.
	sp := l.world.Players[shooter]
	st := weapon.Stats(s.Weapon)
	rng := fixedp.FromInt(st.Range)

	// Accumulate damage per target across all pellets (a shotgun can land
	// several pellets on the same target up close).
	dmgByTarget := make(map[int]int32)
	for _, dir := range weapon.PelletDirs(fixedp.Fixed(s.AimX), fixedp.Fixed(s.AimY), s.Weapon) {
		bestTarget := -1
		var bestDist fixedp.Fixed
		for slot := 0; slot < sim.MaxPlayers; slot++ {
			if slot == shooter {
				continue
			}
			tp := past.Players[slot]
			if !tp.Occupied || tp.Health <= 0 {
				continue
			}
			if !hit.RayHitsCircle(sp.PosX, sp.PosY, dir[0], dir[1],
				tp.PosX, tp.PosY, hit.PlayerRadius, rng) {
				continue
			}
			// A wall between shooter and target blocks the pellet.
			if !lineClear(sp.PosX, sp.PosY, tp.PosX, tp.PosY) {
				continue
			}
			dx := tp.PosX.Sub(sp.PosX)
			dy := tp.PosY.Sub(sp.PosY)
			d := dx.Mul(dx).Add(dy.Mul(dy))
			if bestTarget == -1 || d < bestDist {
				bestTarget = slot
				bestDist = d
			}
		}
		if bestTarget != -1 {
			dmgByTarget[bestTarget] += st.Damage
		}
	}
	if len(dmgByTarget) == 0 {
		return protocol.Hit{}, false
	}

	// Apply damage to every target hit; report the one that took the most.
	primary, primaryDmg := -1, int32(0)
	for slot, dmg := range dmgByTarget {
		live := &l.world.Players[slot]
		live.Health -= dmg
		if live.Health < 0 {
			live.Health = 0
		}
		if dmg > primaryDmg {
			primary, primaryDmg = slot, dmg
		}
	}
	metrics.HitsTotal.Inc()
	return protocol.Hit{
		Shooter:      uint8(shooter),
		Target:       uint8(primary),
		Damage:       primaryDmg,
		TargetHealth: l.world.Players[primary].Health,
	}, true
}
