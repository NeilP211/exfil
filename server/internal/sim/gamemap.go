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

// Walls is the map's walls. See protocol/SIMULATION.md (SIM_VERSION 3).
// Eight segments form an outer ring around a central spawn room with four
// doorway gaps (N/S/E/W) to peek around. Arena is 200x200, spawn centre (100,100).
var Walls = [8]Wall{
	wall(50, 50, 58, 92),     // top-left vertical
	wall(50, 50, 92, 58),     // top-left horizontal
	wall(142, 50, 150, 92),   // top-right vertical
	wall(108, 50, 150, 58),   // top-right horizontal
	wall(50, 108, 58, 150),   // bottom-left vertical
	wall(50, 142, 92, 150),   // bottom-left horizontal
	wall(142, 108, 150, 150), // bottom-right vertical
	wall(108, 142, 150, 150), // bottom-right horizontal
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
