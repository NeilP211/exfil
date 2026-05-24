package hub

import (
	"testing"

	"github.com/NeilP211/exfil/server/internal/fixedp"
	"github.com/NeilP211/exfil/server/internal/gamemap"
	"github.com/NeilP211/exfil/server/internal/sim"
)

// TestMapConnectivity floods the open space from the player spawn over a coarse
// grid and asserts that every extraction-zone centre and every default scav
// spawn is reachable. This guarantees the maze is navigable — you can reach an
// exit, and scavs can path to the objectives — without hand-tracing corridors.
func TestMapConnectivity(t *testing.T) {
	const step = 2          // grid resolution, whole units
	const n = 200 / step    // cells per axis
	blocked := func(cx, cy int) bool {
		return sim.PointInWall(fixedp.FromInt(int32(cx*step)), fixedp.FromInt(int32(cy*step)))
	}
	inBounds := func(cx, cy int) bool { return cx >= 0 && cx <= n && cy >= 0 && cy <= n }

	visited := make([][]bool, n+1)
	for i := range visited {
		visited[i] = make([]bool, n+1)
	}
	sx, sy := 100/step, 100/step // spawn cell
	if blocked(sx, sy) {
		t.Fatal("spawn (100,100) is inside a wall")
	}
	visited[sx][sy] = true
	queue := [][2]int{{sx, sy}}
	dirs := [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}}
	for len(queue) > 0 {
		c := queue[0]
		queue = queue[1:]
		for _, d := range dirs {
			nx, ny := c[0]+d[0], c[1]+d[1]
			if inBounds(nx, ny) && !visited[nx][ny] && !blocked(nx, ny) {
				visited[nx][ny] = true
				queue = append(queue, [2]int{nx, ny})
			}
		}
	}
	reachable := func(ux, uy int32) bool {
		cx, cy := int(ux)/step, int(uy)/step
		return inBounds(cx, cy) && visited[cx][cy]
	}

	for _, z := range gamemap.ExtractionZones() {
		cx := (int32(z.MinX) + int32(z.MaxX)) / 2 >> 16
		cy := (int32(z.MinY) + int32(z.MaxY)) / 2 >> 16
		if !reachable(cx, cy) {
			t.Fatalf("extraction zone %q centre (%d,%d) is not reachable from spawn", z.Name, cx, cy)
		}
	}
	for i, s := range defaultScavSpawns() {
		if !reachable(int32(s.PosX)>>16, int32(s.PosY)>>16) {
			t.Fatalf("scav spawn %d (%d,%d) is not reachable from spawn", i, int32(s.PosX)>>16, int32(s.PosY)>>16)
		}
	}
}
