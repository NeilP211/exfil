// Package scav is server-authoritative AI: wandering "scav" bots that chase
// and attack players. Scavs are not part of the deterministic simulation —
// they are server-side game state, like loot.
package scav

import (
	"github.com/NeilP211/exfil/server/internal/fixedp"
	"github.com/NeilP211/exfil/server/internal/hit"
	"github.com/NeilP211/exfil/server/internal/sim"
	"github.com/NeilP211/exfil/server/internal/simrng"
)

const (
	ScavMaxHealth  = 50
	scavDamage     = 6
	attackCooldown = 24  // ticks between attacks (~0.4s at 64Hz)
	aggroRadius    = 22  // whole units
	attackRadius   = 2   // whole units
	shotRange      = 60
	respawnDelay   = 320 // ticks a dead scav waits before reviving (~5s at 64Hz)
)

var (
	moveStep = fixedp.Fixed(1024).Mul(fixedp.FromInt(6)) // matches player units/tick
	arena    = fixedp.FromInt(100)
	zero     = fixedp.Fixed(0)
)

// Spawn is where a scav starts.
type Spawn struct {
	PosX, PosY fixedp.Fixed
}

// PlayerPos is a player's position passed into the AI each tick.
type PlayerPos struct {
	Slot  int
	X, Y  fixedp.Fixed
	Alive bool
}

// Attack is a scav hitting a player this tick.
type Attack struct {
	Slot   int
	Damage int32
}

// Scav is one AI bot.
type Scav struct {
	ID       uint32
	PosX     fixedp.Fixed
	PosY     fixedp.Fixed
	Health   int32
	cooldown int
	spawnX   fixedp.Fixed
	spawnY   fixedp.Fixed
	respawn  int // ticks remaining until this dead scav revives
}

// Field is all the scavs in a match.
type Field struct {
	scavs []Scav
	rng   *simrng.Pcg32
}

// NewField spawns scavs at the given points.
func NewField(spawns []Spawn, seed uint64) *Field {
	fld := &Field{rng: simrng.Seeded(seed)}
	for i, s := range spawns {
		fld.scavs = append(fld.scavs, Scav{
			ID: uint32(i + 1), PosX: s.PosX, PosY: s.PosY, Health: ScavMaxHealth,
			spawnX: s.PosX, spawnY: s.PosY,
		})
	}
	return fld
}

// Alive returns the living scavs.
func (fld *Field) Alive() []Scav {
	out := make([]Scav, 0, len(fld.scavs))
	for _, s := range fld.scavs {
		if s.Health > 0 {
			out = append(out, s)
		}
	}
	return out
}

// Update advances every scav one tick against the given player positions,
// returning any attacks that landed this tick.
func (fld *Field) Update(players []PlayerPos) []Attack {
	var attacks []Attack
	for i := range fld.scavs {
		s := &fld.scavs[i]
		if s.Health <= 0 {
			// Dead: count down, then revive at the original spawn point.
			if s.respawn > 0 {
				s.respawn--
				if s.respawn == 0 {
					s.Health = ScavMaxHealth
					s.PosX, s.PosY = s.spawnX, s.spawnY
					s.cooldown = 0
				}
			}
			continue
		}
		if s.cooldown > 0 {
			s.cooldown--
		}
		target, ok := fld.nearestPlayer(s, players)
		if ok {
			dx := target.X.Sub(s.PosX)
			dy := target.Y.Sub(s.PosY)
			if absUnits(dx) <= attackRadius && absUnits(dy) <= attackRadius {
				if s.cooldown == 0 {
					attacks = append(attacks, Attack{Slot: target.Slot, Damage: scavDamage})
					s.cooldown = attackCooldown
				}
			} else {
				fld.step(s, signStep(dx), signStep(dy))
			}
		} else {
			// Wander: a random cardinal/diagonal nudge.
			fld.step(s, fld.randAxis(), fld.randAxis())
		}
	}
	return attacks
}

// ResolveShot damages the nearest scav along a ray; returns the scav id, whether
// it died, and whether anything was hit.
func (fld *Field) ResolveShot(ox, oy, dx, dy, maxRange fixedp.Fixed) (uint32, bool, bool) {
	best := -1
	var bestDist fixedp.Fixed
	for i := range fld.scavs {
		s := &fld.scavs[i]
		if s.Health <= 0 {
			continue
		}
		if !hit.RayHitsCircle(ox, oy, dx, dy, s.PosX, s.PosY, hit.PlayerRadius, maxRange) {
			continue
		}
		ddx := s.PosX.Sub(ox)
		ddy := s.PosY.Sub(oy)
		d := ddx.Mul(ddx).Add(ddy.Mul(ddy))
		if best == -1 || d < bestDist {
			best, bestDist = i, d
		}
	}
	if best == -1 {
		return 0, false, false
	}
	s := &fld.scavs[best]
	s.Health -= 25
	if s.Health <= 0 {
		s.respawn = respawnDelay // schedule a revive
	}
	return s.ID, s.Health <= 0, true
}

func (fld *Field) nearestPlayer(s *Scav, players []PlayerPos) (PlayerPos, bool) {
	best := PlayerPos{}
	found := false
	var bestD int64
	for _, p := range players {
		if !p.Alive {
			continue
		}
		dx := int64(p.X.ToInt() - s.PosX.ToInt())
		dy := int64(p.Y.ToInt() - s.PosY.ToInt())
		d := dx*dx + dy*dy
		if d > int64(aggroRadius)*int64(aggroRadius) {
			continue
		}
		if !found || d < bestD {
			best, bestD, found = p, d, true
		}
	}
	return best, found
}

// step moves a scav by a signed direction, axis-separated and wall-aware.
func (fld *Field) step(s *Scav, sx, sy fixedp.Fixed) {
	candX := s.PosX.Add(sx.Mul(moveStep)).ClampTo(zero, arena)
	if !sim.PointInWall(candX, s.PosY) {
		s.PosX = candX
	}
	candY := s.PosY.Add(sy.Mul(moveStep)).ClampTo(zero, arena)
	if !sim.PointInWall(s.PosX, candY) {
		s.PosY = candY
	}
}

func (fld *Field) randAxis() fixedp.Fixed {
	return signFromU32(fld.rng.NextU32())
}

func signFromU32(v uint32) fixedp.Fixed {
	switch v % 3 {
	case 0:
		return fixedp.FromInt(-1)
	case 1:
		return fixedp.Fixed(0)
	default:
		return fixedp.FromInt(1)
	}
}

func signStep(d fixedp.Fixed) fixedp.Fixed {
	if d > 0 {
		return fixedp.FromInt(1)
	}
	if d < 0 {
		return fixedp.FromInt(-1)
	}
	return fixedp.Fixed(0)
}

func absUnits(d fixedp.Fixed) int32 {
	v := d.ToInt()
	if v < 0 {
		return -v
	}
	return v
}
