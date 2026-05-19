package sim

import (
	"testing"

	"github.com/NeilP211/exfil/server/internal/fixedp"
)

func TestSpawnPointIsClear(t *testing.T) {
	if PointInWall(fixedp.FromInt(50), fixedp.FromInt(50)) {
		t.Fatal("spawn point must be clear of walls")
	}
}

func TestWallInteriorIsBlocked(t *testing.T) {
	if !PointInWall(fixedp.FromInt(22), fixedp.FromInt(40)) {
		t.Fatal("a point inside wall 1 must be blocked")
	}
}

func TestOpenGroundIsClear(t *testing.T) {
	if PointInWall(fixedp.FromInt(10), fixedp.FromInt(90)) {
		t.Fatal("open ground must be clear")
	}
}
