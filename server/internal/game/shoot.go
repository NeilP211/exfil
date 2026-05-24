package game

import (
	"github.com/NeilP211/exfil/server/internal/fixedp"
	"github.com/NeilP211/exfil/server/internal/hit"
	"github.com/NeilP211/exfil/server/internal/metrics"
	"github.com/NeilP211/exfil/server/internal/protocol"
	"github.com/NeilP211/exfil/server/internal/sim"
)

// ShotDamage is the health removed by one validated hit.
const ShotDamage int32 = 25

// shotRange is how far a shot travels, in whole units.
var shotRange = fixedp.FromInt(60)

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
// shot's view tick (lag compensation), applies damage to the closest valid
// target, and returns the authoritative Hit. ok is false if nothing was hit.
func (l *Loop) ResolveShot(shooter int, s protocol.Shoot) (protocol.Hit, bool) {
	past := l.RewindTo(s.ViewTick)

	l.mu.Lock()
	defer l.mu.Unlock()

	sp := past.Players[shooter]
	if !sp.Occupied || sp.Health <= 0 {
		return protocol.Hit{}, false
	}
	aimX := fixedp.Fixed(s.AimX)
	aimY := fixedp.Fixed(s.AimY)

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
		if !hit.RayHitsCircle(sp.PosX, sp.PosY, aimX, aimY,
			tp.PosX, tp.PosY, hit.PlayerRadius, shotRange) {
			continue
		}
		// A wall between shooter and target blocks the shot (line of sight).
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
	if bestTarget == -1 {
		return protocol.Hit{}, false
	}

	live := &l.world.Players[bestTarget]
	live.Health -= ShotDamage
	if live.Health < 0 {
		live.Health = 0
	}
	metrics.HitsTotal.Inc()
	return protocol.Hit{
		Shooter:      uint8(shooter),
		Target:       uint8(bestTarget),
		Damage:       ShotDamage,
		TargetHealth: live.Health,
	}, true
}
