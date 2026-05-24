//! The deterministic tick step. See protocol/SIMULATION.md.

use crate::fixed::Fixed;
use crate::world::{PlayerInput, WorldState, ARENA, ARENA_ZERO, MAX_PLAYERS};

/// Q16.16 constants from the simulation contract.
const MOVE_SPEED: Fixed = Fixed::from_int(9); // units/sec
const DT: Fixed = Fixed(1024); // 1/64 sec in Q16.16
const DIAG: Fixed = Fixed(46341); // ~0.70711

/// Advance the world by exactly one 64Hz tick.
pub fn step(world: &mut WorldState, inputs: &[PlayerInput; MAX_PLAYERS]) {
    #[allow(clippy::needless_range_loop)] // ascending slot order is required by the sim contract
    for slot in 0..MAX_PLAYERS {
        if !world.players[slot].occupied {
            continue;
        }
        // A downed player (health <= 0) is frozen: no movement is applied.
        if world.players[slot].health <= 0 {
            continue;
        }
        let inp = inputs[slot];
        let diagonal = inp.move_x != 0 && inp.move_y != 0;
        let axis = |v: i8| -> Fixed {
            if v == 0 {
                Fixed(0)
            } else {
                let unit = if diagonal { DIAG } else { Fixed::from_int(1) };
                let signed = if v < 0 { Fixed(-unit.0) } else { unit };
                signed.mul(MOVE_SPEED).mul(DT)
            }
        };
        let dx = axis(inp.move_x);
        let dy = axis(inp.move_y);
        let p = &mut world.players[slot];
        let cand_x = p.pos_x.add(dx).clamp_to(ARENA_ZERO, ARENA);
        if !crate::map::point_in_wall(cand_x, p.pos_y) {
            p.pos_x = cand_x;
        }
        let cand_y = p.pos_y.add(dy).clamp_to(ARENA_ZERO, ARENA);
        if !crate::map::point_in_wall(p.pos_x, cand_y) {
            p.pos_y = cand_y;
        }
    }
    world.tick = world.tick.wrapping_add(1);
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::fixed::Fixed;
    use crate::world::{PlayerInput, WorldState, MAX_PLAYERS};

    fn idle() -> [PlayerInput; MAX_PLAYERS] {
        [PlayerInput::default(); MAX_PLAYERS]
    }

    #[test]
    fn step_increments_tick() {
        let mut w = WorldState::new();
        step(&mut w, &idle());
        assert_eq!(w.tick, 1);
    }

    #[test]
    fn moving_right_increases_x() {
        let mut w = WorldState::new();
        w.spawn(0);
        let start = w.players[0].pos_x;
        let mut inputs = idle();
        inputs[0].move_x = 1;
        step(&mut w, &inputs);
        assert!(w.players[0].pos_x > start);
    }

    #[test]
    fn dead_player_does_not_move() {
        let mut w = WorldState::new();
        w.spawn(0);
        w.players[0].health = 0;
        let start = w.players[0].pos_x;
        let mut inputs = idle();
        inputs[0].move_x = 1;
        for _ in 0..16 {
            step(&mut w, &inputs);
        }
        assert_eq!(w.players[0].pos_x, start); // a downed player is frozen
    }

    #[test]
    fn idle_player_does_not_move() {
        let mut w = WorldState::new();
        w.spawn(0);
        let start = w.players[0].pos_x;
        step(&mut w, &idle());
        assert_eq!(w.players[0].pos_x, start);
    }

    #[test]
    fn movement_is_clamped_to_arena() {
        let mut w = WorldState::new();
        w.spawn(0);
        w.players[0].pos_x = Fixed::from_int(199);
        let mut inputs = idle();
        inputs[0].move_x = 1;
        for _ in 0..600 {
            step(&mut w, &inputs);
        }
        assert!(w.players[0].pos_x <= Fixed::from_int(200));
    }

    #[test]
    fn player_cannot_walk_into_a_wall() {
        let mut w = WorldState::new();
        w.spawn(0);
        // Put the player just left of the x[63,68] grid wall and push right.
        w.players[0].pos_x = Fixed::from_int(60);
        w.players[0].pos_y = Fixed::from_int(70);
        let mut inputs = idle();
        inputs[0].move_x = 1;
        for _ in 0..600 {
            step(&mut w, &inputs);
        }
        // The player is stopped before entering the wall.
        assert!(w.players[0].pos_x < Fixed::from_int(63));
    }

    #[test]
    fn player_slides_along_a_wall() {
        let mut w = WorldState::new();
        w.spawn(0);
        // Drive flush into the x[63,68] grid wall's left face (y in [41,91]).
        w.players[0].pos_x = Fixed::from_int(60);
        w.players[0].pos_y = Fixed::from_int(70);
        let mut push_x = idle();
        push_x[0].move_x = 1;
        for _ in 0..600 {
            step(&mut w, &push_x);
        }
        // Now flush against the face: pushing up-right slides along y, x blocked.
        let start_y = w.players[0].pos_y;
        let mut diag = idle();
        diag[0].move_x = 1;
        diag[0].move_y = 1;
        step(&mut w, &diag);
        assert!(w.players[0].pos_y > start_y); // slid along y
        assert!(w.players[0].pos_x < Fixed::from_int(63)); // x still blocked
    }
}
