package gamemap

import (
	"testing"

	"github.com/NeilP211/exfil/server/internal/fixedp"
)

func TestExtractionZonesExist(t *testing.T) {
	if len(ExtractionZones()) < 2 {
		t.Fatal("the map needs at least two extraction zones")
	}
}

func TestExtractionZoneContains(t *testing.T) {
	z := ExtractionZones()[0]
	cx := fixedp.Fixed((int32(z.MinX) + int32(z.MaxX)) / 2)
	cy := fixedp.Fixed((int32(z.MinY) + int32(z.MaxY)) / 2)
	if !z.Contains(cx, cy) {
		t.Fatal("zone must contain its own centre")
	}
	if z.Contains(fixedp.FromInt(-5), fixedp.FromInt(-5)) {
		t.Fatal("zone must not contain a far-away point")
	}
}

func TestExtractionZoneTimedAvailability(t *testing.T) {
	z := ExtractionZones()[0]
	if z.IsOpen(z.OpenTick - 1) {
		t.Fatal("zone must be closed before its open tick")
	}
	if !z.IsOpen(z.OpenTick) {
		t.Fatal("zone must be open at its open tick")
	}
	if z.IsOpen(z.CloseTick + 1) {
		t.Fatal("zone must be closed after its close tick")
	}
}

func TestLootSpawnsExist(t *testing.T) {
	if len(LootSpawns()) < 3 {
		t.Fatal("the map needs at least three loot spawns")
	}
}
