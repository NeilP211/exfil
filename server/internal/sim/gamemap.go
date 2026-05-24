package sim

import "github.com/NeilP211/exfil/server/internal/fixedp"

// Wall is an axis-aligned wall rectangle. MUST match sim/src/map.rs.
type Wall struct {
	MinX, MinY, MaxX, MaxY fixedp.Fixed
}

func wall(minX, minY, maxX, maxY int32) Wall {
	return Wall{
		MinX: fixedp.FromInt(minX),
		MinY: fixedp.FromInt(minY),
		MaxX: fixedp.FromInt(maxX),
		MaxY: fixedp.FromInt(maxY),
	}
}

// Walls is the map's walls. See protocol/SIMULATION.md (SIM_VERSION 4). MUST
// match sim/src/map.rs. A 3x3 grid of rooms (200x200) with ~18u doorway gaps
// plus interior cover pillars — a maze of corridors/corners. Spawn centre
// (100,100); the centre room has four doorways (N/S/E/W).
var Walls = [18]Wall{
	wall(63, 0, 68, 23),
	wall(63, 41, 68, 91),
	wall(63, 109, 68, 159),
	wall(63, 177, 68, 200),
	wall(132, 0, 137, 23),
	wall(132, 41, 137, 91),
	wall(132, 109, 137, 159),
	wall(132, 177, 137, 200),
	wall(0, 63, 91, 68),
	wall(109, 63, 200, 68),
	wall(0, 132, 91, 137),
	wall(109, 132, 200, 137),
	wall(82, 82, 92, 92),
	wall(108, 108, 118, 118),
	wall(28, 28, 40, 40),
	wall(160, 28, 172, 40),
	wall(28, 160, 40, 172),
	wall(160, 160, 172, 172),
}

// PointInWall reports whether (x,y) lies inside any wall (closed interval).
func PointInWall(x, y fixedp.Fixed) bool {
	for _, w := range Walls {
		if x >= w.MinX && x <= w.MaxX && y >= w.MinY && y <= w.MaxY {
			return true
		}
	}
	return false
}
