package scav

import (
	"sync"

	"github.com/NeilP211/exfil/server/internal/fixedp"
	"github.com/NeilP211/exfil/server/internal/sim"
)

// Grid-based navigation so scavs route around walls instead of grinding into
// them. Scavs are server-only (not part of the deterministic sim), so this can
// use real wall geometry freely.

const (
	navCell = 4              // grid cell size in whole units
	navN    = 200 / navCell  // cells per axis (arena is 200x200)
)

var (
	navBlocked [navN][navN]bool
	navOnce    sync.Once
)

// buildNavGrid marks each cell whose centre lies inside a wall as blocked.
// Walls are >=5u, so every wall covers at least one cell centre.
func buildNavGrid() {
	for cx := 0; cx < navN; cx++ {
		for cy := 0; cy < navN; cy++ {
			wx := fixedp.FromInt(int32(cx*navCell + navCell/2))
			wy := fixedp.FromInt(int32(cy*navCell + navCell/2))
			navBlocked[cx][cy] = sim.PointInWall(wx, wy)
		}
	}
}

func navClamp(c int) int {
	if c < 0 {
		return 0
	}
	if c >= navN {
		return navN - 1
	}
	return c
}

func navCellOf(x, y fixedp.Fixed) (int, int) {
	return navClamp(int(x.ToInt()) / navCell), navClamp(int(y.ToInt()) / navCell)
}

// navStep returns a cardinal/diagonal step direction (each axis -1/0/+1) that
// moves a unit at (sx,sy) toward (tx,ty) while routing around walls, via a BFS
// flow field from the target. Falls back to a direct step when no path exists
// or the two points share a cell.
func navStep(sx, sy, tx, ty fixedp.Fixed) (fixedp.Fixed, fixedp.Fixed) {
	navOnce.Do(buildNavGrid)
	direct := func() (fixedp.Fixed, fixedp.Fixed) {
		return signStep(tx.Sub(sx)), signStep(ty.Sub(sy))
	}
	scx, scy := navCellOf(sx, sy)
	tcx, tcy := navCellOf(tx, ty)
	if (scx == tcx && scy == tcy) || navBlocked[tcx][tcy] {
		return direct()
	}

	const unreached = -1
	var dist [navN][navN]int
	for i := range dist {
		for j := range dist[i] {
			dist[i][j] = unreached
		}
	}
	dist[tcx][tcy] = 0
	queue := [][2]int{{tcx, tcy}}
	card := [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}}
	for len(queue) > 0 {
		c := queue[0]
		queue = queue[1:]
		for _, d := range card {
			nx, ny := c[0]+d[0], c[1]+d[1]
			if nx < 0 || nx >= navN || ny < 0 || ny >= navN {
				continue
			}
			if navBlocked[nx][ny] || dist[nx][ny] != unreached {
				continue
			}
			dist[nx][ny] = dist[c[0]][c[1]] + 1
			queue = append(queue, [2]int{nx, ny})
		}
	}
	if dist[scx][scy] == unreached {
		return direct()
	}

	// Greedy descent: step to the open neighbour with the lowest distance.
	// Diagonals only when both orthogonal cells are open (no corner cutting).
	best := dist[scx][scy]
	bx, by := 0, 0
	for ddx := -1; ddx <= 1; ddx++ {
		for ddy := -1; ddy <= 1; ddy++ {
			if ddx == 0 && ddy == 0 {
				continue
			}
			nx, ny := scx+ddx, scy+ddy
			if nx < 0 || nx >= navN || ny < 0 || ny >= navN || navBlocked[nx][ny] {
				continue
			}
			if ddx != 0 && ddy != 0 && (navBlocked[scx+ddx][scy] || navBlocked[scx][scy+ddy]) {
				continue
			}
			if dist[nx][ny] != unreached && dist[nx][ny] < best {
				best = dist[nx][ny]
				bx, by = ddx, ddy
			}
		}
	}
	if bx == 0 && by == 0 {
		return direct()
	}
	return fixedp.FromInt(int32(bx)), fixedp.FromInt(int32(by))
}
