package weapon

import (
	"testing"

	"github.com/NeilP211/exfil/server/internal/fixedp"
)

func TestStatsDifferPerWeapon(t *testing.T) {
	if Stats(Sniper).Damage <= Stats(Pistol).Damage {
		t.Fatal("the sniper should hit harder than the pistol")
	}
	if Stats(Sniper).Range <= Stats(Pistol).Range {
		t.Fatal("the sniper should outrange the pistol")
	}
	if Stats(Shotgun).Pellets <= 1 {
		t.Fatal("the shotgun should fire multiple pellets")
	}
	if Stats(99).Damage != Stats(Pistol).Damage {
		t.Fatal("an unknown weapon should fall back to the pistol")
	}
}

func TestPelletDirsFanOut(t *testing.T) {
	aimX, aimY := fixedp.FromInt(1), fixedp.Fixed(0) // aim +x

	if got := len(PelletDirs(aimX, aimY, Pistol)); got != 1 {
		t.Fatalf("a single-pellet weapon should return one direction, got %d", got)
	}

	dirs := PelletDirs(aimX, aimY, Shotgun)
	if len(dirs) != Stats(Shotgun).Pellets {
		t.Fatalf("shotgun should return %d pellet directions, got %d", Stats(Shotgun).Pellets, len(dirs))
	}
	// The pellets must actually spread: the first and last differ in y.
	if dirs[0][1] == dirs[len(dirs)-1][1] {
		t.Fatal("shotgun pellets should fan out, not all point the same way")
	}
}
