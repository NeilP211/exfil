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
