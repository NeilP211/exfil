// Package scav is server-authoritative AI: wandering "scav" bots that chase
// and attack players. Scavs are not part of the deterministic simulation —
// they are server-side game state, like loot.
package scav

import (
	"math"

	"github.com/NeilP211/exfil/server/internal/fixedp"
	"github.com/NeilP211/exfil/server/internal/hit"
	"github.com/NeilP211/exfil/server/internal/sim"
	"github.com/NeilP211/exfil/server/internal/simrng"
)

const (
	ScavMaxHealth  = 50
	scavDamage     = 6
	scavShotDamage = 8
	attackCooldown = 24  // ticks between melee attacks (~0.4s at 64Hz)
	fireCooldown   = 40  // ticks between ranged shots (~0.6s at 64Hz)
	aggroRadius    = 40  // whole units — acquire/engage range
	attackRadius   = 2   // whole units — melee range
	shotRange      = 55  // whole units — max range a scav will fire
	respawnDelay   = 320 // ticks a dead scav waits before reviving (~5s at 64Hz)
)

var (
	moveStep = fixedp.Fixed(1024).Mul(fixedp.FromInt(6)) // slightly slower than the player (9)
	arena    = fixedp.FromInt(200)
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

// Attack is a scav hitting a player this tick (melee or ranged damage).
type Attack struct {
	Slot   int
	Damage int32
}

// Shot is a ranged shot a scav fired this tick, in world units. Carried to the
// clients so they can draw a tracer and muzzle flash.
type Shot struct {
	FromX, FromY fixedp.Fixed
	ToX, ToY     fixedp.Fixed
	TargetSlot   int
}

// Scav is one AI bot.
type Scav struct {
	ID       uint32
	PosX     fixedp.Fixed
	PosY     fixedp.Fixed
	Health   int32
	Heading  uint8 // facing, quantized 0..255 (↦ 0..2π)
	cooldown int   // melee cooldown
	fireCD   int   // ranged-shot cooldown
	spawnX   fixedp.Fixed
	spawnY   fixedp.Fixed
	respawn  int // ticks remaining until this dead scav revives

	// Cached RL action (recomputed every few ticks; see policy.go).
	rlMX, rlMY int
	rlShoot    bool
	rlDecideIn int

	// RL vision + memory: who this scav is tracking, where it believes they are,
	// and how long it has gone without line of sight. targetSlot < 0 = none.
	targetSlot   int
	knownX       fixedp.Fixed
	knownY       fixedp.Fixed
	blind        int

	// Wander roam target, used when no player is detected.
	wanderX, wanderY fixedp.Fixed
	wanderTicks      int
	idleTicks        int // pausing in place ("stop and chill") while roaming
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
			spawnX: s.PosX, spawnY: s.PosY, targetSlot: -1,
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
// returning the attacks (melee or ranged damage) and the ranged shots fired
// this tick.
func (fld *Field) Update(players []PlayerPos) ([]Attack, []Shot) {
	var attacks []Attack
	var shots []Shot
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
					s.fireCD = 0
					s.targetSlot = -1 // back at spawn: it has not seen anyone yet
				}
			}
			continue
		}
		if s.cooldown > 0 {
			s.cooldown--
		}
		if s.fireCD > 0 {
			s.fireCD--
		}

		// RL-driven scavs use vision + memory targeting and the trained policy.
		if rlActive() {
			a, sh := fld.scavRLStep(s, players)
			attacks = append(attacks, a...)
			shots = append(shots, sh...)
			continue
		}

		target, ok := fld.nearestPlayer(s, players)
		if !ok {
			// Wander: a random cardinal/diagonal nudge.
			sx, sy := fld.randAxis(), fld.randAxis()
			fld.step(s, sx, sy)
			s.Heading = quantizeHeading(sx, sy)
			continue
		}

		dx := target.X.Sub(s.PosX)
		dy := target.Y.Sub(s.PosY)
		s.Heading = quantizeHeading(dx, dy)

		if absUnits(dx) <= attackRadius && absUnits(dy) <= attackRadius {
			// Point-blank: melee.
			if s.cooldown == 0 {
				attacks = append(attacks, Attack{Slot: target.Slot, Damage: scavDamage})
				s.cooldown = attackCooldown
			}
			continue
		}

		// In aggro but not point-blank: fire if in range, off cooldown, and the
		// line to the target is unobstructed. Either way, keep advancing.
		if withinShotRange(dx, dy) && s.fireCD == 0 &&
			lineOfSight(s.PosX, s.PosY, target.X, target.Y) {
			shots = append(shots, Shot{
				FromX: s.PosX, FromY: s.PosY,
				ToX: target.X, ToY: target.Y, TargetSlot: target.Slot,
			})
			attacks = append(attacks, Attack{Slot: target.Slot, Damage: scavShotDamage})
			s.fireCD = fireCooldown
		}
		// Advance toward the target, routing around walls via the nav grid.
		nsx, nsy := navStep(s.PosX, s.PosY, target.X, target.Y)
		fld.step(s, nsx, nsy)
	}
	return attacks, shots
}

// withinShotRange reports whether a target offset is within firing range.
func withinShotRange(dx, dy fixedp.Fixed) bool {
	x := int64(dx.ToInt())
	y := int64(dy.ToInt())
	return x*x+y*y <= int64(shotRange)*int64(shotRange)
}

// lineOfSight reports whether the segment from (ox,oy) to (tx,ty) is clear of
// walls, sampled at ~1-unit steps.
func lineOfSight(ox, oy, tx, ty fixedp.Fixed) bool {
	dx := tx.Sub(ox)
	dy := ty.Sub(oy)
	// The length is taken in int64: squared lengths past ~181 units exceed the
	// Q16.16 range, and a wrapped value would skip the wall checks entirely.
	steps := int(math.Sqrt(float64(int64(dx)*int64(dx)+int64(dy)*int64(dy))) / (1 << fixedp.FracBits))
	for i := 1; i < steps; i++ {
		frac := fixedp.FromInt(int32(i)).Div(fixedp.FromInt(int32(steps)))
		if sim.PointInWall(ox.Add(dx.Mul(frac)), oy.Add(dy.Mul(frac))) {
			return false
		}
	}
	return true
}

// quantizeHeading maps a direction vector to a 0..255 facing byte. The raw
// fixed-point values keep their ratio, so atan2 on them is fine.
func quantizeHeading(dx, dy fixedp.Fixed) uint8 {
	a := math.Atan2(float64(int32(dy)), float64(int32(dx)))
	if a < 0 {
		a += 2 * math.Pi
	}
	return uint8(a / (2 * math.Pi) * 256)
}

// ResolveShot damages the nearest scav along a ray; returns the scav id, whether
// it died, and whether anything was hit.
func (fld *Field) ResolveShot(ox, oy, dx, dy, maxRange fixedp.Fixed, damage int32) (uint32, bool, bool) {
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
		// A wall between shooter and scav blocks the shot (line of sight).
		if !lineOfSight(ox, oy, s.PosX, s.PosY) {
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
	s.Health -= damage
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
