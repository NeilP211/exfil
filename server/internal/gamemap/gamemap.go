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

// ExtractionZones returns the map's extraction zones (north and south, beyond
// the centre doorways). Both stay open for the whole raid: the standalone
// server's loop tick runs continuously from process start, so a global tick
// window would close the zones a few minutes after the SERVER booted (not the
// player's raid) and never reopen. The IsOpen mechanism is kept for a future
// match lifecycle; here the window simply spans the entire tick range.
func ExtractionZones() []ExtractionZone {
	const everOpen = ^uint32(0) // open until tick wrap (~2 years at 64Hz)
	return []ExtractionZone{
		zone("north", 88, 4, 112, 16, 0, everOpen),
		zone("south", 88, 184, 112, 196, 0, everOpen),
	}
}

// LootSpawns returns where loot starts on the map. High-value loot sits in
// the exposed centre; safer loot hugs the edges.
func LootSpawns() []loot.Spawn {
	return []loot.Spawn{
		{Type: loot.Ammo, PosX: fixedp.FromInt(24), PosY: fixedp.FromInt(100)},   // west outer
		{Type: loot.Ammo, PosX: fixedp.FromInt(176), PosY: fixedp.FromInt(100)},  // east outer
		{Type: loot.Medkit, PosX: fixedp.FromInt(100), PosY: fixedp.FromInt(160)}, // toward south doorway
		{Type: loot.Valuable, PosX: fixedp.FromInt(100), PosY: fixedp.FromInt(100)}, // exposed centre (spawn)
		{Type: loot.Valuable, PosX: fixedp.FromInt(70), PosY: fixedp.FromInt(100)},  // central room
	}
}
