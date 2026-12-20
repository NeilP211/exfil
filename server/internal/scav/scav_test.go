package scav

import (
	"math"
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

// Roaming scavs must keep out of the central spawn room so a just-spawned
// player has breathing room: no random roam target may land in the keep-out.
func TestWanderTargetsAvoidSpawnCentre(t *testing.T) {
	fld := NewField([]Spawn{{PosX: f(45), PosY: f(45)}}, 7)
	s := &fld.scavs[0]
	for i := 0; i < 500; i++ {
		x, y := fld.randomRoamPoint(s)
		dx := int64(x.ToInt() - 100)
		dy := int64(y.ToInt() - 100)
		if dx*dx+dy*dy < int64(spawnKeepOut)*int64(spawnKeepOut) {
			t.Fatalf("roam target (%d,%d) landed inside the spawn keep-out", x.ToInt(), y.ToInt())
		}
		hx := int64(x.ToInt() - 45)
		hy := int64(y.ToInt() - 45)
		if hx*hx+hy*hy > int64(roamRadius)*int64(roamRadius) {
			t.Fatalf("roam target (%d,%d) strayed beyond roamRadius of home", x.ToInt(), y.ToInt())
		}
	}
}

// Over a long roam with no players present, the four default corner scavs must
// never wander into the player's spawn area: each stays well clear of the
// arena centre (100,100), so a freshly-spawned player is not piled on.
func TestScavsLeaveSpawnAreaClear(t *testing.T) {
	corners := []Spawn{
		{PosX: f(45), PosY: f(45)}, {PosX: f(155), PosY: f(45)},
		{PosX: f(45), PosY: f(155)}, {PosX: f(155), PosY: f(155)},
	}
	fld := NewField(corners, 0x5CA0)
	minD := math.MaxFloat64
	for i := 0; i < 3000; i++ {
		fld.Update(nil)
		for _, s := range fld.Alive() {
			dx := float64(s.PosX.ToInt() - 100)
			dy := float64(s.PosY.ToInt() - 100)
			if d := math.Hypot(dx, dy); d < minD {
				minD = d
			}
		}
	}
	if minD < 25 {
		t.Fatalf("a roaming scav came within %.0fu of spawn centre; expected breathing room", minD)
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
	// Exercise the heuristic nav routing specifically, so disable the RL policy
	// (it strafes and peeks rather than beelining).
	defer func(prev bool) { useRL = prev }(useRL)
	useRL = false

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

// Squared segment lengths past ~181 units exceed the Q16.16 range, so a long
// sight line across the arena must still be checked against the walls instead
// of the length wrapping and reading as a clear line.
func TestLineOfSightLongSegmentIsBlockedByWalls(t *testing.T) {
	// (45,45) to (195,195) is ~212 units and crosses the centre room walls.
	if lineOfSight(f(45), f(45), f(195), f(195)) {
		t.Fatal("a long sight line through walls must be blocked")
	}
}
