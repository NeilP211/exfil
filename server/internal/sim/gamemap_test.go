package sim

import (
	"testing"

	"github.com/NeilP211/exfil/server/internal/fixedp"
)

func TestSpawnPointIsClear(t *testing.T) {
	if PointInWall(fixedp.FromInt(100), fixedp.FromInt(100)) {
		t.Fatal("spawn point must be clear of walls")
	}
}

func TestWallInteriorIsBlocked(t *testing.T) {
	if !PointInWall(fixedp.FromInt(65), fixedp.FromInt(70)) {
		t.Fatal("a point inside the x[63,68] grid wall must be blocked")
	}
}

func TestOpenGroundIsClear(t *testing.T) {
	if PointInWall(fixedp.FromInt(10), fixedp.FromInt(90)) {
		t.Fatal("open ground must be clear")
	}
}
