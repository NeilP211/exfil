//! World state and player input types. See protocol/SIMULATION.md.

use crate::fixed::Fixed;

pub const MAX_PLAYERS: usize = 6;
pub const ARENA: Fixed = Fixed::from_int(200);
pub const ARENA_ZERO: Fixed = Fixed(0);

/// One player's authoritative state.
#[derive(Clone, Copy, Debug, Default)]
pub struct PlayerState {
    pub occupied: bool,
    pub pos_x: Fixed,
    pub pos_y: Fixed,
    pub health: i32,
}

/// Per-tick input for one player. Move axes are each in {-1, 0, +1}.
#[derive(Clone, Copy, Debug, Default)]
pub struct PlayerInput {
    pub move_x: i8,
    pub move_y: i8,
}

/// The full authoritative world.
#[derive(Clone, Debug)]
pub struct WorldState {
    pub tick: u32,
    pub players: [PlayerState; MAX_PLAYERS],
}

impl WorldState {
    pub fn new() -> Self {
        WorldState { tick: 0, players: [PlayerState::default(); MAX_PLAYERS] }
    }

    /// Place a fresh player into `slot` at the arena centre.
    pub fn spawn(&mut self, slot: usize) {
        self.players[slot] = PlayerState {
            occupied: true,
            pos_x: Fixed::from_int(100),
            pos_y: Fixed::from_int(100),
            health: 100,
        };
    }
}

impl Default for WorldState {
    fn default() -> Self {
        Self::new()
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn fresh_world_is_empty() {
        let w = WorldState::new();
        assert_eq!(w.tick, 0);
        assert!(w.players.iter().all(|p| !p.occupied));
    }

    #[test]
    fn spawn_occupies_a_slot() {
        let mut w = WorldState::new();
        w.spawn(2);
        assert!(w.players[2].occupied);
        assert_eq!(w.players[2].health, 100);
    }

    #[test]
    fn default_input_is_idle() {
        let i = PlayerInput::default();
        assert_eq!(i.move_x, 0);
        assert_eq!(i.move_y, 0);
    }
}
