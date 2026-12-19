package game

import (
	"testing"

	"github.com/NeilP211/exfil/server/internal/protocol"
	"github.com/NeilP211/exfil/server/internal/sim"
)

func TestShotHitsLinedUpTarget(t *testing.T) {
	loop := NewLoop()
	loop.AddPlayer(0)
	loop.AddPlayer(1)
	loop.SetPosForTest(0, 10, 10)
	loop.SetPosForTest(1, 20, 10)
	loop.Tick()
	viewTick := loop.World().Tick

	hit, ok := loop.ResolveShot(0, protocol.Shoot{
		ViewTick: viewTick, AimX: 65536, AimY: 0,
	})
	if !ok {
		t.Fatal("a lined-up shot should register a hit")
	}
	if hit.Shooter != 0 || hit.Target != 1 {
		t.Fatalf("wrong hit parties: %+v", hit)
	}
	if hit.TargetHealth != 100-hit.Damage {
		t.Fatalf("damage not applied consistently: %+v", hit)
	}
}

func TestWeaponDamageVaries(t *testing.T) {
	fire := func(weapon uint8) int32 {
		loop := NewLoop()
		loop.AddPlayer(0)
		loop.AddPlayer(1)
		loop.SetPosForTest(0, 10, 10)
		loop.SetPosForTest(1, 20, 10)
		loop.Tick()
		h, ok := loop.ResolveShot(0, protocol.Shoot{
			ViewTick: loop.World().Tick, AimX: 65536, AimY: 0, Weapon: weapon,
		})
		if !ok {
			t.Fatalf("weapon %d should hit the lined-up target", weapon)
		}
		return h.Damage
	}
	if fire(2) <= fire(0) { // sniper vs pistol
		t.Fatal("the sniper should deal more damage than the pistol")
	}
}

func TestShotMissesWhenAimIsOff(t *testing.T) {
	loop := NewLoop()
	loop.AddPlayer(0)
	loop.AddPlayer(1)
	loop.SetPosForTest(0, 10, 10)
	loop.SetPosForTest(1, 20, 10)
	loop.Tick()
	_, ok := loop.ResolveShot(0, protocol.Shoot{
		ViewTick: loop.World().Tick, AimX: 0, AimY: 65536,
	})
	if ok {
		t.Fatal("a shot aimed away from every target should miss")
	}
}

func TestShotBlockedByWall(t *testing.T) {
	loop := NewLoop()
	loop.AddPlayer(0)
	loop.AddPlayer(1)
	// The y[63,68] grid wall sits between shooter (50,55) and target (50,80).
	loop.SetPosForTest(0, 50, 55)
	loop.SetPosForTest(1, 50, 80)
	loop.Tick()
	if _, ok := loop.ResolveShot(0, protocol.Shoot{
		ViewTick: loop.World().Tick, AimX: 0, AimY: 65536,
	}); ok {
		t.Fatal("a shot through a wall must not register a hit")
	}
}

func TestDeadShooterCannotHit(t *testing.T) {
	loop := NewLoop()
	loop.AddPlayer(0)
	loop.AddPlayer(1)
	loop.SetPosForTest(0, 10, 10)
	loop.SetPosForTest(1, 20, 10)
	loop.SetHealthForTest(0, 0) // shooter is down
	loop.Tick()
	if _, ok := loop.ResolveShot(0, protocol.Shoot{
		ViewTick: loop.World().Tick, AimX: 65536, AimY: 0,
	}); ok {
		t.Fatal("a downed shooter must not register hits")
	}
}

func TestLagCompensationUsesRewoundPositions(t *testing.T) {
	loop := NewLoop()
	loop.AddPlayer(0)
	loop.AddPlayer(1)
	loop.SetPosForTest(0, 10, 10)
	loop.SetPosForTest(1, 20, 10)
	loop.Tick()
	pastTick := loop.World().Tick

	for i := 0; i < 15; i++ {
		loop.SubmitInput(1, uint32(i+1), sim.PlayerInput{MoveY: 1})
		loop.Tick()
	}
	if _, ok := loop.ResolveShot(0, protocol.Shoot{
		ViewTick: pastTick, AimX: 65536, AimY: 0,
	}); !ok {
		t.Fatal("lag compensation should hit the target at its rewound position")
	}
	if _, ok := loop.ResolveShot(0, protocol.Shoot{
		ViewTick: loop.World().Tick, AimX: 65536, AimY: 0,
	}); ok {
		t.Fatal("against the current world the moved target should not be hit")
	}
}

// Lag compensation rewinds the targets to the shooter's view tick, but the shot
// leaves from where the shooter is now: the client aims from its predicted
// position, which the server's live position matches once it has applied the
// inputs sent before the shot (the scav resolver also uses the live position).
func TestShotLeavesFromShootersCurrentPosition(t *testing.T) {
	loop := NewLoop()
	loop.AddPlayer(0)
	loop.AddPlayer(1)
	loop.SetPosForTest(0, 100, 75)
	loop.SetPosForTest(1, 120, 77) // stationary target
	loop.Tick()
	viewTick := loop.World().Tick

	// The shooter strafes +y for 15 ticks (~2u) before the shot is resolved.
	for i := 0; i < 15; i++ {
		loop.SubmitInput(0, uint32(i+1), sim.PlayerInput{MoveY: 1})
		loop.Tick()
	}
	sp := loop.World().Players[0]
	tp := loop.World().Players[1]
	if _, ok := loop.ResolveShot(0, protocol.Shoot{
		ViewTick: viewTick,
		AimX:     int32(tp.PosX - sp.PosX),
		AimY:     int32(tp.PosY - sp.PosY),
	}); !ok {
		t.Fatal("a shot aimed from the shooter's current position should hit")
	}
}
