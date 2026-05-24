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
