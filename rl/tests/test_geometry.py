import math

from exfil_rl import geometry as geo


def test_los_clear_in_open():
    # Two points in the open centre with nothing between them.
    assert geo.has_line_of_sight(95.0, 100.0, 105.0, 100.0)


def test_los_blocked_by_grid_wall():
    # Straddle the x[63,68] grid wall away from the doorways.
    assert not geo.has_line_of_sight(55.0, 75.0, 80.0, 75.0)


def test_los_blocked_by_center_pillar():
    # The pillar [82,82,92,92] sits between these two points.
    assert not geo.has_line_of_sight(80.0, 87.0, 95.0, 87.0)


def test_raycast_hits_arena_edge():
    # Facing +x from near the right edge in open ground returns a short distance.
    d = geo.raycast_distance(195.0, 100.0, 0.0)
    assert d <= 6.0


def test_raycast_into_wall_is_short():
    # Just left of the x[63,68] wall, ray east hits it quickly.
    d = geo.raycast_distance(60.0, 75.0, 0.0)
    assert d < 10.0
