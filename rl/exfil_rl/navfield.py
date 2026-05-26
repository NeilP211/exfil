"""Maze-aware navigation field: geodesic distance to the nearest extraction pad.

Straight-line distance shaping fails in a maze because the gradient points
through walls, trapping the agent. This precomputes a multi-source BFS distance
field (over a grid of free cells) from the pads, so shaping follows the real
path through doorways and the agent gets a correct "which way to the exit"
gradient.

The field is static (walls and pads do not move), so it is built once.
"""

from __future__ import annotations

import heapq
import math

from . import geometry as geo

_NEIGHBORS = [(-1, -1), (-1, 0), (-1, 1), (0, -1), (0, 1), (1, -1), (1, 0), (1, 1)]
_SQRT2 = math.sqrt(2.0)


def _blocked(cx: float, cy: float) -> bool:
    if cx < 0 or cx > geo.ARENA_UNITS or cy < 0 or cy > geo.ARENA_UNITS:
        return True
    for min_x, min_y, max_x, max_y in geo.WALL_BOXES:
        if min_x <= cx <= max_x and min_y <= cy <= max_y:
            return True
    return False


class NavField:
    def __init__(self, pads, pad_radius: float, cell: float = 2.0):
        self.cell = cell
        self.n = int(geo.ARENA_UNITS / cell)
        n = self.n
        INF = float("inf")
        dist = [[INF] * n for _ in range(n)]
        blocked = [[_blocked((i + 0.5) * cell, (j + 0.5) * cell) for j in range(n)] for i in range(n)]

        pq: list = []
        for i in range(n):
            for j in range(n):
                if blocked[i][j]:
                    continue
                cx, cy = (i + 0.5) * cell, (j + 0.5) * cell
                if any(geo.distance(cx, cy, px, py) <= pad_radius for px, py in pads):
                    dist[i][j] = 0.0
                    pq.append((0.0, i, j))
        heapq.heapify(pq)

        # 8-connected Dijkstra with sqrt(2) diagonal cost -> a true geodesic.
        while pq:
            d, i, j = heapq.heappop(pq)
            if d > dist[i][j]:
                continue
            for di, dj in _NEIGHBORS:
                ni, nj = i + di, j + dj
                if not (0 <= ni < n and 0 <= nj < n) or blocked[ni][nj]:
                    continue
                nd = d + (_SQRT2 if di and dj else 1.0)
                if nd < dist[ni][nj]:
                    dist[ni][nj] = nd
                    heapq.heappush(pq, (nd, ni, nj))

        self.dist = dist
        self.blocked = blocked
        self._max = max(
            (dist[i][j] for i in range(n) for j in range(n) if dist[i][j] != INF),
            default=1.0,
        )

    def _cell(self, x: float, y: float) -> tuple[int, int]:
        i = min(max(int(x / self.cell), 0), self.n - 1)
        j = min(max(int(y / self.cell), 0), self.n - 1)
        return i, j

    def distance_units(self, x: float, y: float) -> float:
        """Geodesic distance to the nearest pad, in world units."""
        i, j = self._cell(x, y)
        d = self.dist[i][j]
        if d == float("inf"):
            d = self._max + 5.0  # unreachable cell: treat as far
        return d * self.cell

    def gradient(self, x: float, y: float) -> tuple[float, float]:
        """Unit direction toward the steepest descent in geodesic distance.

        This is the agent's "exit compass" observation; (0,0) on a pad cell."""
        i, j = self._cell(x, y)
        here = self.dist[i][j]
        if here == 0.0 or here == float("inf"):
            return 0.0, 0.0
        best, best_d = (0, 0), here
        for di, dj in _NEIGHBORS:
            ni, nj = i + di, j + dj
            if 0 <= ni < self.n and 0 <= nj < self.n and self.dist[ni][nj] < best_d:
                best_d, best = self.dist[ni][nj], (di, dj)
        norm = (best[0] ** 2 + best[1] ** 2) ** 0.5
        if norm == 0:
            return 0.0, 0.0
        return best[0] / norm, best[1] / norm
