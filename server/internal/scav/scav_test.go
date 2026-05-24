package scav

import (
	"testing"

	"github.com/NeilP211/exfil/server/internal/fixedp"
)

func f(n int32) fixedp.Fixed { return fixedp.FromInt(n) }

func TestScavWandersWhenNoPlayerNear(t *testing.T) {
	fld := NewField([]Spawn{{PosX: f(100), PosY: f(100)}}, 1)
	start := fld.Alive()[0]
	// No players in range — the scav should still move (wander), deterministically.
	for i := 0; i < 64; i++ {
		fld.Update(nil)
	}
	end := fld.Alive()[0]
	if end.PosX == start.PosX && end.PosY == start.PosY {
		t.Fatal("a scav with no target should wander, not sit still")
	}
}

func TestScavChasesNearbyPlayer(t *testing.T) {
	fld := NewField([]Spawn{{PosX: f(100), PosY: f(100)}}, 1)
	// Player a few units to the +x side, within aggro range.
	players := []PlayerPos{{Slot: 0, X: f(110), Y: f(100), Alive: true}}
	startX := fld.Alive()[0].PosX
	for i := 0; i < 32; i++ {
		fld.Update(players)
	}
	if fld.Alive()[0].PosX <= startX {
		t.Fatal("a scav should move toward a nearby player")
	}
}

func TestScavAttacksAdjacentPlayer(t *testing.T) {
	fld := NewField([]Spawn{{PosX: f(100), PosY: f(100)}}, 1)
	players := []PlayerPos{{Slot: 2, X: f(101), Y: f(100), Alive: true}}
	var totalDmg int32
	var shotCount int
	for i := 0; i < 64; i++ {
		attacks, shots := fld.Update(players)
		shotCount += len(shots)
		for _, atk := range attacks {
			if atk.Slot != 2 {
				t.Fatalf("attack targeted wrong slot: %d", atk.Slot)
			}
			totalDmg += atk.Damage
		}
	}
	if totalDmg == 0 {
		t.Fatal("an adjacent player should be attacked")
	}
	if shotCount != 0 {
		t.Fatalf("a point-blank scav should melee, not fire ranged shots; got %d", shotCount)
	}
}

func TestScavShootsPlayerInRangeWithLineOfSight(t *testing.T) {
	fld := NewField([]Spawn{{PosX: f(100), PosY: f(100)}}, 1)
	// Player 20u away on +y, beyond melee, within shot range, clear line (the
	// central spawn room is open).
	players := []PlayerPos{{Slot: 3, X: f(100), Y: f(120), Alive: true}}
	var shotCount, shotDmg int32
	for i := 0; i < 16; i++ {
		attacks, shots := fld.Update(players)
		for _, s := range shots {
			if s.TargetSlot != 3 {
				t.Fatalf("shot targeted wrong slot: %d", s.TargetSlot)
			}
			shotCount++
		}
		for _, a := range attacks {
			shotDmg += a.Damage
		}
	}
	if shotCount == 0 {
		t.Fatal("a scav with a clear line should fire at a player in range")
	}
	if shotDmg == 0 {
		t.Fatal("ranged shots should damage the target")
	}
}

func TestScavHoldsFireThroughWall(t *testing.T) {
	// The y[63,68] grid wall sits between this scav and the player.
	fld := NewField([]Spawn{{PosX: f(70), PosY: f(45)}}, 1)
	players := []PlayerPos{{Slot: 0, X: f(70), Y: f(80), Alive: true}}
	var shotCount int
	for i := 0; i < 64; i++ {
		_, shots := fld.Update(players)
		shotCount += len(shots)
	}
	if shotCount != 0 {
		t.Fatalf("a scav with no line of sight must not fire; got %d shots", shotCount)
	}
}

func TestScavPathsAroundWall(t *testing.T) {
	// Scav in the centre room, player in the north room — within aggro range
	// but behind the y[63,68] grid wall, so the direct line is blocked and the
	// scav must route through the doorway to close in.
	fld := NewField([]Spawn{{PosX: f(80), PosY: f(75)}}, 1)
	target := []PlayerPos{{Slot: 0, X: f(95), Y: f(55), Alive: true}}
	distSq := func() int64 {
		s := fld.Alive()[0]
		dx := int64(s.PosX.ToInt()) - 95
		dy := int64(s.PosY.ToInt()) - 55
		return dx*dx + dy*dy
	}
	start := distSq()
	for i := 0; i < 600; i++ {
		fld.Update(target)
	}
	if got := distSq(); got >= start/2 {
		t.Fatalf("scav should route around the wall toward the player (start distSq=%d, got=%d)", start, got)
	}
}

func TestScavShotBlockedByWall(t *testing.T) {
	// Scav behind the y[63,68] grid wall; a shot fired through the wall from the
	// other side must not hit it.
	fld := NewField([]Spawn{{PosX: f(50), PosY: f(80)}}, 1)
	id := fld.Alive()[0].ID
	// Fire from (50,55) straight down (+y) at the scav; the wall is between them.
	if hitID, _, ok := fld.ResolveShot(f(50), f(55), f(0), f(1), f(60), 25); ok && hitID == id {
		t.Fatal("a shot through a wall must not hit the scav")
	}
}

func TestScavShotKillsScav(t *testing.T) {
	fld := NewField([]Spawn{{PosX: f(100), PosY: f(100)}}, 1)
	id := fld.Alive()[0].ID
	// Fire enough shots straight at it from (80,100) along +x (clear line).
	killed := false
	for i := 0; i < 20 && !killed; i++ {
		if hitID, k, ok := fld.ResolveShot(f(80), f(100), f(1), f(0), f(60), 25); ok && hitID == id {
			killed = k
		}
	}
	if !killed {
		t.Fatal("repeated lined-up shots should kill the scav")
	}
	if len(fld.Alive()) != 0 {
		t.Fatal("a killed scav must leave the alive set")
	}
}

func TestScavRespawnsAfterDelay(t *testing.T) {
	fld := NewField([]Spawn{{PosX: f(100), PosY: f(100)}}, 1)
	id := fld.Alive()[0].ID
	// Kill it (50 hp, 25 per shot → 2 hits).
	for i := 0; i < 2; i++ {
		fld.ResolveShot(f(80), f(100), f(1), f(0), f(60), 25)
	}
	if len(fld.Alive()) != 0 {
		t.Fatal("scav should be dead after two hits")
	}
	// Tick out the respawn delay (no players → it just counts down).
	for i := 0; i < respawnDelay; i++ {
		fld.Update(nil)
	}
	alive := fld.Alive()
	if len(alive) != 1 {
		t.Fatalf("scav should have respawned, got %d alive", len(alive))
	}
	if alive[0].ID != id || alive[0].Health != ScavMaxHealth {
		t.Fatalf("respawned scav should be full health with same id, got %+v", alive[0])
	}
	if alive[0].PosX != f(100) || alive[0].PosY != f(100) {
		t.Fatalf("respawned scav should be at its spawn, got (%d,%d)", alive[0].PosX.ToInt(), alive[0].PosY.ToInt())
	}
}
