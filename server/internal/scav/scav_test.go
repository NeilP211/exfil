package scav

import (
	"testing"

	"github.com/NeilP211/exfil/server/internal/fixedp"
)

func f(n int32) fixedp.Fixed { return fixedp.FromInt(n) }

func TestScavWandersWhenNoPlayerNear(t *testing.T) {
	fld := NewField([]Spawn{{PosX: f(50), PosY: f(50)}}, 1)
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
	fld := NewField([]Spawn{{PosX: f(50), PosY: f(50)}}, 1)
	// Player a few units to the +x side, within aggro range.
	players := []PlayerPos{{Slot: 0, X: f(60), Y: f(50), Alive: true}}
	startX := fld.Alive()[0].PosX
	for i := 0; i < 32; i++ {
		fld.Update(players)
	}
	if fld.Alive()[0].PosX <= startX {
		t.Fatal("a scav should move toward a nearby player")
	}
}

func TestScavAttacksAdjacentPlayer(t *testing.T) {
	fld := NewField([]Spawn{{PosX: f(50), PosY: f(50)}}, 1)
	players := []PlayerPos{{Slot: 2, X: f(51), Y: f(50), Alive: true}}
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
	fld := NewField([]Spawn{{PosX: f(50), PosY: f(50)}}, 1)
	// Player 15u away on +y, beyond melee, within shot range, clear line.
	players := []PlayerPos{{Slot: 3, X: f(50), Y: f(65), Alive: true}}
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
	// Wall [20,20,25,60] sits between this scav and the player.
	fld := NewField([]Spawn{{PosX: f(15), PosY: f(40)}}, 1)
	players := []PlayerPos{{Slot: 0, X: f(40), Y: f(40), Alive: true}}
	var shotCount int
	for i := 0; i < 64; i++ {
		_, shots := fld.Update(players)
		shotCount += len(shots)
	}
	if shotCount != 0 {
		t.Fatalf("a scav with no line of sight must not fire; got %d shots", shotCount)
	}
}

func TestScavShotKillsScav(t *testing.T) {
	fld := NewField([]Spawn{{PosX: f(60), PosY: f(50)}}, 1)
	id := fld.Alive()[0].ID
	// Fire enough shots straight at it from the origin along +x.
	killed := false
	for i := 0; i < 20 && !killed; i++ {
		if hitID, k, ok := fld.ResolveShot(f(50), f(50), f(1), f(0), f(60)); ok && hitID == id {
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
	fld := NewField([]Spawn{{PosX: f(60), PosY: f(50)}}, 1)
	id := fld.Alive()[0].ID
	// Kill it (50 hp, 25 per shot → 2 hits).
	for i := 0; i < 2; i++ {
		fld.ResolveShot(f(50), f(50), f(1), f(0), f(60))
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
	if alive[0].PosX != f(60) || alive[0].PosY != f(50) {
		t.Fatalf("respawned scav should be at its spawn, got (%d,%d)", alive[0].PosX.ToInt(), alive[0].PosY.ToInt())
	}
}
