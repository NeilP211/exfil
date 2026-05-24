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
	// The IsOpen window predicate (exercised with an explicitly timed zone; the
	// shipped zones stay open for the whole raid).
	z := zone("timed", 0, 0, 10, 10, 100, 200)
	if z.IsOpen(99) {
		t.Fatal("zone must be closed before its open tick")
	}
	if !z.IsOpen(100) {
		t.Fatal("zone must be open at its open tick")
	}
	if !z.IsOpen(150) {
		t.Fatal("zone must be open within its window")
	}
	if z.IsOpen(201) {
		t.Fatal("zone must be closed after its close tick")
	}
}

func TestShippedExtractionZonesAlwaysOpen(t *testing.T) {
	// Regression: zones must not close based on global server uptime, or
	// extraction becomes impossible after the server has run a few minutes.
	for _, z := range ExtractionZones() {
		if !z.IsOpen(0) || !z.IsOpen(1_000_000) {
			t.Fatalf("zone %q must stay open across the whole raid", z.Name)
		}
	}
}

func TestLootSpawnsExist(t *testing.T) {
	if len(LootSpawns()) < 3 {
		t.Fatal("the map needs at least three loot spawns")
	}
}
