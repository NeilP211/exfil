//! Client-side prediction and reconciliation.

use exfil_sim::fixed::Fixed;
use exfil_sim::step::step;
use exfil_sim::world::{PlayerInput, PlayerState, WorldState, MAX_PLAYERS};

/// One unacknowledged input awaiting server confirmation.
#[derive(Clone, Copy, Debug)]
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
    last_correction: Fixed,
}

impl Predictor {
    /// Create a predictor for `local_slot`, seeded with an initial world.
    pub fn new(local_slot: usize, initial: WorldState) -> Self {
        Predictor {
            local_slot,
            predicted: initial,
            pending: Vec::new(),
            next_seq: 1,
            last_correction: Fixed(0),
        }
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

    /// Reconcile against an authoritative world. Inputs at or before
    /// `acked_seq` are dropped; the rest are replayed from the authoritative
    /// local position. Records the correction distance for diagnostics.
    pub fn reconcile(&mut self, authoritative: &WorldState, acked_seq: u32) {
        let before = self.predicted.players[self.local_slot];

        // Adopt the authoritative world as the new prediction base.
        self.predicted = authoritative.clone();

        // Drop acked inputs (wrap-around aware: keep seq strictly newer).
        self.pending
            .retain(|p| (p.seq.wrapping_sub(acked_seq) as i32) > 0);

        // Replay the remaining unacked inputs from the corrected state.
        let replay: Vec<PlayerInput> = self.pending.iter().map(|p| p.input).collect();
        for input in replay {
            self.step_local(input);
        }

        let after = self.predicted.players[self.local_slot];
        self.last_correction = distance(before, after);
    }

    /// Distance the most recent reconcile moved the local player. Zero means
    /// prediction matched the server exactly.
    pub fn last_correction(&self) -> Fixed {
        self.last_correction
    }
}

/// Manhattan distance between two player positions, in Q16.16 units. Used as a
/// cheap, division-free prediction-error magnitude.
fn distance(a: PlayerState, b: PlayerState) -> Fixed {
    let dx = a.pos_x.0.wrapping_sub(b.pos_x.0).abs();
    let dy = a.pos_y.0.wrapping_sub(b.pos_y.0).abs();
    Fixed(dx.wrapping_add(dy))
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

    #[test]
    fn reconcile_drops_acked_inputs() {
        let mut p = Predictor::new(0, world_with_local());
        for _ in 0..10 {
            p.predict(PlayerInput { move_x: 1, move_y: 0 });
        }
        // Server acked through seq 6: inputs 7..=10 remain pending.
        let auth = world_with_local();
        p.reconcile(&auth, 6);
        assert_eq!(p.pending_len(), 4);
    }

    #[test]
    fn perfect_prediction_needs_no_correction() {
        // The server applied exactly what the client predicted, so after
        // reconciling the correction distance is zero.
        let mut p = Predictor::new(0, world_with_local());
        let mut server = world_with_local();
        let input = PlayerInput { move_x: 1, move_y: 1 };
        for _ in 0..5 {
            p.predict(input);
            let mut inputs = [PlayerInput::default(); exfil_sim::world::MAX_PLAYERS];
            inputs[0] = input;
            exfil_sim::step::step(&mut server, &inputs);
        }
        p.reconcile(&server, 5);
        assert_eq!(p.pending_len(), 0);
        assert_eq!(p.last_correction(), exfil_sim::fixed::Fixed(0));
        assert_eq!(p.local().pos_x, server.players[0].pos_x);
    }

    #[test]
    fn divergent_server_state_corrects_the_client() {
        let mut p = Predictor::new(0, world_with_local());
        for _ in 0..5 {
            p.predict(PlayerInput { move_x: 1, move_y: 0 });
        }
        // Server says the player never moved (e.g. inputs were lost).
        let auth = world_with_local();
        p.reconcile(&auth, 5);
        assert_eq!(p.local().pos_x, auth.players[0].pos_x);
        assert!(p.last_correction() > exfil_sim::fixed::Fixed(0));
    }
}
