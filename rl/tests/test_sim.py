from pathlib import Path

from exfil_rl.sim import (
    WorldState,
    fx_mul,
    from_int,
    hash_world,
    point_in_wall,
    step,
    validate_against_corpus,
)

CORPUS = Path(__file__).resolve().parents[2] / "protocol" / "corpus" / "sim_trace.json"


def test_corpus_bit_exact():
    """The whole point: our movement matches the Rust sim hash-for-hash."""
    n = validate_against_corpus(CORPUS)
    assert n == 2000


def test_fixed_mul_matches_contract():
    # one cardinal step = 9 units/s / 64 = 0.140625 units = 9216 raw.
    one = from_int(1)
    speed = from_int(9)
    dt = 1024
    assert fx_mul(fx_mul(one, speed), dt) == 9216


def test_point_in_wall():
    assert point_in_wall(from_int(65), from_int(70))   # inside a grid wall
    assert not point_in_wall(from_int(100), from_int(100))  # spawn is clear


def test_hash_changes_on_spawn():
    w = WorldState()
    before = hash_world(w)
    w.spawn(0)
    assert hash_world(w) != before


def test_dead_player_frozen():
    w = WorldState()
    w.spawn(0)
    w.players[0].health = 0
    x0 = w.players[0].pos_x
    for _ in range(16):
        step(w, [(1, 0)] + [(0, 0)] * 5)
    assert w.players[0].pos_x == x0
