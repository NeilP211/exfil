// Package sim is the Go authoritative simulation. It MUST match the Rust
// sim crate exactly — see protocol/SIMULATION.md.
package sim

import "github.com/NeilP211/exfil/server/internal/fixedp"

const MaxPlayers = 6

var (
	arena     = fixedp.FromInt(200)
	arenaZero = fixedp.Fixed(0)
	moveSpeed = fixedp.FromInt(9)
	dt        = fixedp.Fixed(1024)
	diag      = fixedp.Fixed(46341)
)

// PlayerState is one player's authoritative state.
type PlayerState struct {
	Occupied bool
	PosX     fixedp.Fixed
	PosY     fixedp.Fixed
	Health   int32
}

// PlayerInput is one player's per-tick input. Axes are each in {-1,0,+1}.
type PlayerInput struct {
	MoveX int8
	MoveY int8
}

// WorldState is the full authoritative world.
type WorldState struct {
	Tick    uint32
	Players [MaxPlayers]PlayerState
}

func NewWorld() WorldState { return WorldState{} }

// Spawn places a fresh player into slot at the arena centre.
func (w *WorldState) Spawn(slot int) {
	w.Players[slot] = PlayerState{
		Occupied: true,
		PosX:     fixedp.FromInt(100),
		PosY:     fixedp.FromInt(100),
		Health:   100,
	}
}

// FixedFromWire converts a raw wire int32 to a fixed-point value.
func FixedFromWire(v int32) fixedp.Fixed { return fixedp.Fixed(v) }

// Step advances the world by exactly one 64Hz tick.
func Step(w *WorldState, inputs *[MaxPlayers]PlayerInput) {
	for slot := 0; slot < MaxPlayers; slot++ {
		if !w.Players[slot].Occupied {
			continue
		}
		// A downed player (health <= 0) is frozen: no movement is applied.
		if w.Players[slot].Health <= 0 {
			continue
		}
		in := inputs[slot]
		diagonal := in.MoveX != 0 && in.MoveY != 0
		axis := func(v int8) fixedp.Fixed {
			if v == 0 {
				return 0
			}
			unit := fixedp.FromInt(1)
			if diagonal {
				unit = diag
			}
			if v < 0 {
				unit = -unit
			}
			return unit.Mul(moveSpeed).Mul(dt)
		}
		p := &w.Players[slot]
		candX := p.PosX.Add(axis(in.MoveX)).ClampTo(arenaZero, arena)
		if !PointInWall(candX, p.PosY) {
			p.PosX = candX
		}
		candY := p.PosY.Add(axis(in.MoveY)).ClampTo(arenaZero, arena)
		if !PointInWall(p.PosX, candY) {
			p.PosY = candY
		}
	}
	w.Tick++
}
