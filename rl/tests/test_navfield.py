from exfil_rl.env import NAVFIELD, PAD_RADIUS, PADS
from exfil_rl import geometry as geo


def test_distance_zero_on_pad():
    px, py = PADS[0]
    assert NAVFIELD.distance_units(px, py) <= 4.0


def test_distance_grows_with_geodesic_path():
    # The opposite spawn corner is far from a pad through the maze.
    near = NAVFIELD.distance_units(*PADS[0])
    far = NAVFIELD.distance_units(18.0, 18.0)
    assert far > near + 50.0


def test_geodesic_at_least_straightline_to_region():
    # The field targets the pad region (radius PAD_RADIUS), so its geodesic is
    # at least the straight-line distance to the region edge: a real path length.
    x, y = 18.0, 18.0
    geodesic = NAVFIELD.distance_units(x, y)
    straight_center = min(geo.distance(x, y, px, py) for px, py in PADS)
    assert geodesic >= straight_center - PAD_RADIUS - NAVFIELD.cell


def test_gradient_is_unit_or_zero():
    gx, gy = NAVFIELD.gradient(18.0, 18.0)
    norm = (gx * gx + gy * gy) ** 0.5
    assert abs(norm - 1.0) < 1e-6  # a real direction away from the pad
    # On a pad cell the gradient is zero.
    zx, zy = NAVFIELD.gradient(*PADS[0])
    assert (zx, zy) == (0.0, 0.0)
