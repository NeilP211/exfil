// Package gamemap holds non-physics map metadata: extraction zones and loot
// spawn points. Wall geometry lives in the simulation (server/internal/sim).
package gamemap

import (
	"github.com/NeilP211/exfil/server/internal/fixedp"
	"github.com/NeilP211/exfil/server/internal/loot"
)

// ExtractionZone is a rectangular region a player can extract from while the
// zone is open. Ticks are 64Hz authoritative ticks.
type ExtractionZone struct {
	Name                   string
	MinX, MinY, MaxX, MaxY fixedp.Fixed
	OpenTick, CloseTick    uint32
}

// Contains reports whether (x,y) lies within the zone (closed interval).
func (z ExtractionZone) Contains(x, y fixedp.Fixed) bool {
	return x >= z.MinX && x <= z.MaxX && y >= z.MinY && y <= z.MaxY
}

// IsOpen reports whether the zone accepts extractions at the given tick.
func (z ExtractionZone) IsOpen(tick uint32) bool {
	return tick >= z.OpenTick && tick <= z.CloseTick
}

func zone(name string, minX, minY, maxX, maxY int32, open, close uint32) ExtractionZone {
	return ExtractionZone{
		Name:      name,
		MinX:      fixedp.FromInt(minX),
		MinY:      fixedp.FromInt(minY),
		MaxX:      fixedp.FromInt(maxX),
		MaxY:      fixedp.FromInt(maxY),
		OpenTick:  open,
		CloseTick: close,
	}
}

// ExtractionZones returns the map's extraction zones. The two zones open at
// staggered times so players must commit to a route. (64Hz: 19200 ≈ 5 min.)
func ExtractionZones() []ExtractionZone {
	return []ExtractionZone{
		zone("north", 44, 2, 56, 8, 3840, 19200),  // opens ~1 min in
		zone("south", 44, 92, 56, 98, 0, 11520),    // open from the start
	}
}

// LootSpawns returns where loot starts on the map. High-value loot sits in
// the exposed centre; safer loot hugs the edges.
func LootSpawns() []loot.Spawn {
	return []loot.Spawn{
		{Type: loot.Ammo, PosX: fixedp.FromInt(12), PosY: fixedp.FromInt(50)},
		{Type: loot.Ammo, PosX: fixedp.FromInt(88), PosY: fixedp.FromInt(50)},
		{Type: loot.Medkit, PosX: fixedp.FromInt(50), PosY: fixedp.FromInt(85)},
		{Type: loot.Valuable, PosX: fixedp.FromInt(50), PosY: fixedp.FromInt(50)},
		{Type: loot.Valuable, PosX: fixedp.FromInt(30), PosY: fixedp.FromInt(50)},
	}
}
