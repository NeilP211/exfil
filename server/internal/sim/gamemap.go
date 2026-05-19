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

// Walls is the map's walls. See protocol/SIMULATION.md (SIM_VERSION 2).
var Walls = [4]Wall{
	wall(20, 20, 25, 60),
	wall(75, 40, 80, 80),
	wall(35, 30, 65, 35),
	wall(40, 68, 60, 72),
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
