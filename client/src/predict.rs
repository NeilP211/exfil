//! Client-side prediction and reconciliation.

use exfil_sim::step::step;
use exfil_sim::world::{PlayerInput, PlayerState, WorldState, MAX_PLAYERS};

/// One unacknowledged input awaiting server confirmation.
#[derive(Clone, Copy, Debug)]
#[allow(dead_code)] // seq and input used in future reconciliation
struct Pending {
    seq: u32,
    input: PlayerInput,
}

/// Predicts the local player by applying inputs immediately and reusing the
/// deterministic simulation, while buffering inputs until the server acks them.
pub struct Predictor {
    local_slot: usize,
    predicted: WorldState,
    pending: Vec<Pending>,
    next_seq: u32,
}

impl Predictor {
    /// Create a predictor for `local_slot`, seeded with an initial world.
    pub fn new(local_slot: usize, initial: WorldState) -> Self {
        Predictor { local_slot, predicted: initial, pending: Vec::new(), next_seq: 1 }
    }

    /// Apply a local input immediately to the predicted world, buffer it for
    /// later reconciliation, and return its sequence number.
    pub fn predict(&mut self, input: PlayerInput) -> u32 {
        let seq = self.next_seq;
        self.next_seq += 1;
        self.pending.push(Pending { seq, input });
        self.step_local(input);
        seq
    }

    /// Step the predicted world applying `input` to the local slot only;
    /// remote slots receive no input this tick (their truth is the snapshot).
    fn step_local(&mut self, input: PlayerInput) {
        let mut inputs = [PlayerInput::default(); MAX_PLAYERS];
        inputs[self.local_slot] = input;
        step(&mut self.predicted, &inputs);
    }

    /// The current predicted state of the local player.
    pub fn local(&self) -> PlayerState {
        self.predicted.players[self.local_slot]
    }

    /// The current predicted world (local prediction + last-known remotes).
    pub fn predicted_world(&self) -> &WorldState {
        &self.predicted
    }

    /// Number of inputs still awaiting server acknowledgement.
    pub fn pending_len(&self) -> usize {
        self.pending.len()
    }

    /// The local player's slot.
    pub fn local_slot(&self) -> usize {
        self.local_slot
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use exfil_sim::world::{PlayerInput, WorldState};

    fn world_with_local() -> WorldState {
        let mut w = WorldState::new();
        w.spawn(0);
        w
    }

    #[test]
    fn predictor_starts_at_spawn() {
        let p = Predictor::new(0, world_with_local());
        assert_eq!(p.local().pos_x, world_with_local().players[0].pos_x);
        assert_eq!(p.pending_len(), 0);
    }

    #[test]
    fn predict_assigns_increasing_sequence_numbers() {
        let mut p = Predictor::new(0, world_with_local());
        let s1 = p.predict(PlayerInput { move_x: 1, move_y: 0 });
        let s2 = p.predict(PlayerInput { move_x: 1, move_y: 0 });
        assert_eq!(s2, s1 + 1);
        assert_eq!(p.pending_len(), 2);
    }

    #[test]
    fn predicting_movement_advances_local_player() {
        let mut p = Predictor::new(0, world_with_local());
        let start = p.local().pos_x;
        p.predict(PlayerInput { move_x: 1, move_y: 0 });
        assert!(p.local().pos_x > start);
    }

    #[test]
    fn prediction_matches_the_simulation() {
        let mut p = Predictor::new(0, world_with_local());
        let mut w = world_with_local();
        let input = PlayerInput { move_x: 1, move_y: 1 };
        for _ in 0..50 {
            p.predict(input);
            let mut inputs = [PlayerInput::default(); exfil_sim::world::MAX_PLAYERS];
            inputs[0] = input;
            exfil_sim::step::step(&mut w, &inputs);
        }
        assert_eq!(p.local().pos_x, w.players[0].pos_x);
        assert_eq!(p.local().pos_y, w.players[0].pos_y);
    }
}
