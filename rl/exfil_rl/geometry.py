"""Geometry for the combat layer: line-of-sight and wall raycasts.

Movement stays in the bit-exact fixed-point sim; this layer works in float
"unit" space (0..200) because it is the RL task on top, not part of the
determinism contract. Walls are the same 18 rectangles as the sim map.
"""

from __future__ import annotations

import math

from .sim import ONE, WALLS

# Walls as float-unit AABBs (min_x, min_y, max_x, max_y).
WALL_BOXES = [(a / ONE, b / ONE, c / ONE, d / ONE) for (a, b, c, d) in WALLS]
ARENA_UNITS = 200.0


def to_units(fixed_val: int) -> float:
    return fixed_val / ONE


def _seg_aabb_hit(x0, y0, x1, y1, box, eps: float = 1e-9) -> bool:
    """Liang-Barsky: does segment (x0,y0)->(x1,y1) intersect the AABB?"""
    min_x, min_y, max_x, max_y = box
    dx, dy = x1 - x0, y1 - y0
    t0, t1 = 0.0, 1.0
    for p, q in ((-dx, x0 - min_x), (dx, max_x - x0), (-dy, y0 - min_y), (dy, max_y - y0)):
        if abs(p) < eps:
            if q < 0:
                return False  # parallel and outside this slab
        else:
            r = q / p
            if p < 0:
                if r > t1:
                    return False
                if r > t0:
                    t0 = r
            else:
                if r < t0:
                    return False
                if r < t1:
                    t1 = r
    return t0 <= t1


def has_line_of_sight(x0, y0, x1, y1) -> bool:
    """True if no wall blocks the segment between the two points."""
    for box in WALL_BOXES:
        if _seg_aabb_hit(x0, y0, x1, y1, box):
            return False
    return True


def _ray_box_entry(x0, y0, dx, dy, box, eps: float = 1e-9) -> float:
    """Entry distance for a ray into an AABB (inf if it never enters ahead)."""
    min_x, min_y, max_x, max_y = box
    t_near, t_far = -math.inf, math.inf
    for o, d, lo, hi in ((x0, dx, min_x, max_x), (y0, dy, min_y, max_y)):
        if abs(d) < eps:
            if o < lo or o > hi:
                return math.inf  # parallel and outside this slab
        else:
            t1, t2 = (lo - o) / d, (hi - o) / d
            if t1 > t2:
                t1, t2 = t2, t1
            t_near = max(t_near, t1)
            t_far = min(t_far, t2)
    if t_near <= t_far and t_far > 0:
        return t_near if t_near > 0 else 0.0
    return math.inf


def raycast_distance(x0, y0, angle, max_dist: float = ARENA_UNITS) -> float:
    """Distance from (x0,y0) along ``angle`` to the nearest wall or arena edge.

    Analytic ray-vs-AABB over the 18 walls plus the arena boundary, so each of
    the agent's 8 cover sensors is O(walls), not a marching loop.
    """
    dx, dy = math.cos(angle), math.sin(angle)
    best = max_dist
    if abs(dx) > 1e-9:
        tx = ((ARENA_UNITS if dx > 0 else 0.0) - x0) / dx
        if tx > 0:
            best = min(best, tx)
    if abs(dy) > 1e-9:
        ty = ((ARENA_UNITS if dy > 0 else 0.0) - y0) / dy
        if ty > 0:
            best = min(best, ty)
    for box in WALL_BOXES:
        t = _ray_box_entry(x0, y0, dx, dy, box)
        if 0 < t < best:
            best = t
    return min(best, max_dist)


def distance(x0, y0, x1, y1) -> float:
    return math.hypot(x1 - x0, y1 - y0)
