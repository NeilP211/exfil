package hit

import (
	"testing"

	"github.com/NeilP211/exfil/server/internal/fixedp"
)

func f(n int32) fixedp.Fixed { return fixedp.FromInt(n) }

func TestShotDownRangeHitsTarget(t *testing.T) {
	if !RayHitsCircle(f(0), f(0), f(1), f(0), f(10), f(0), PlayerRadius, f(50)) {
		t.Fatal("a shot straight at the target should hit")
	}
}

func TestShotMissesOffAxisTarget(t *testing.T) {
	if RayHitsCircle(f(0), f(0), f(1), f(0), f(10), f(5), PlayerRadius, f(50)) {
		t.Fatal("a shot 5 units off-axis should miss a small target")
	}
}

func TestShotBehindShooterMisses(t *testing.T) {
	if RayHitsCircle(f(0), f(0), f(1), f(0), f(-10), f(0), PlayerRadius, f(50)) {
		t.Fatal("a target behind the shooter should not be hit")
	}
}

func TestShotBeyondRangeMisses(t *testing.T) {
	if RayHitsCircle(f(0), f(0), f(1), f(0), f(80), f(0), PlayerRadius, f(50)) {
		t.Fatal("a target past the max range should not be hit")
	}
}

// Squared offsets across the 200-unit arena exceed the Q16.16 range (~32767
// units squared). A far target well off the ray must still miss instead of the
// overflow wrapping negative and reading as a hit.
func TestShotMissesFarOffAxisTarget(t *testing.T) {
	// Shooter at (10,10) firing along +x; the target at (60,195) is only 50u
	// down-range (inside the 55u range) but 185u off to the side.
	if RayHitsCircle(f(10), f(10), f(1), f(0), f(60), f(195), PlayerRadius, f(55)) {
		t.Fatal("a target 185 units off-axis must not be hit")
	}
}
