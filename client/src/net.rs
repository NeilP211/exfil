//! Conversions between wire types and simulation types.

use exfil_protocol::{DeltaSnapshot, Snapshot};
use exfil_sim::fixed::Fixed;
use exfil_sim::world::WorldState;

use crate::interp::InterpBuffer;

/// Rebuild a full `WorldState` from a (full) wire snapshot. Slots not listed
/// in the snapshot are left unoccupied.
pub fn world_from_snapshot(snap: &Snapshot) -> WorldState {
    let mut w = WorldState::new();
    w.tick = snap.tick;
    for p in &snap.players {
        let slot = p.slot as usize;
        w.players[slot].occupied = true;
        w.players[slot].pos_x = Fixed(p.pos_x);
        w.players[slot].pos_y = Fixed(p.pos_y);
        w.players[slot].health = p.health;
    }
    w
}

/// Apply a delta snapshot to the last authoritative world: changed players are
/// overwritten, removed players cleared, and everyone the delta omits (because
/// they did not change) keeps their authoritative state. The base must be the
/// authoritative world, never the prediction: an omitted local player would
/// otherwise carry its predicted position into reconciliation and have its
/// pending inputs replayed twice.
pub fn apply_delta(base: &WorldState, delta: &DeltaSnapshot) -> WorldState {
    let mut w = base.clone();
    w.tick = delta.tick;
    for p in &delta.changed {
        let slot = p.slot as usize;
        w.players[slot].occupied = true;
        w.players[slot].pos_x = Fixed(p.pos_x);
        w.players[slot].pos_y = Fixed(p.pos_y);
        w.players[slot].health = p.health;
    }
    for &slot in &delta.removed {
        w.players[slot as usize].occupied = false;
    }
    w
}

/// Push every occupied remote player's authoritative position at `tick` into
/// its interpolation buffer. Deltas omit players who did not change, so feeding
/// only the changed ones would leave a remote that stopped with no new samples,
/// and the buffer would extrapolate its last velocity forever.
pub fn push_remote_samples(
    world: &WorldState,
    tick: u32,
    local_slot: usize,
    remotes: &mut [InterpBuffer],
) {
    for (s, p) in world.players.iter().enumerate() {
        if s != local_slot && p.occupied {
            remotes[s].push(tick, p.pos_x, p.pos_y);
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use exfil_protocol::{SnapPlayer, Snapshot};
    use exfil_sim::fixed::Fixed;

    #[test]
    fn snapshot_becomes_world() {
        let snap = Snapshot {
            tick: 12,
            ack_seq: 3,
            players: vec![SnapPlayer { slot: 2, pos_x: 100, pos_y: 200, health: 80 }],
        };
        let w = world_from_snapshot(&snap);
        assert_eq!(w.tick, 12);
        assert!(w.players[2].occupied);
        assert_eq!(w.players[2].pos_x, Fixed(100));
        assert_eq!(w.players[2].pos_y, Fixed(200));
        assert_eq!(w.players[2].health, 80);
        assert!(!w.players[0].occupied);
    }

    #[test]
    fn delta_without_the_local_player_replays_pending_inputs_once() {
        use crate::predict::Predictor;
        use exfil_protocol::DeltaSnapshot;
        use exfil_sim::world::PlayerInput;

        // The server still has the local player at spawn, so its delta omits
        // that (unchanged) player, while the client has predicted 5 steps
        // right that the server has not processed yet.
        let mut authoritative = WorldState::new();
        authoritative.spawn(0);
        let mut p = Predictor::new(0, authoritative.clone());
        for _ in 0..5 {
            p.predict(PlayerInput { move_x: 1, move_y: 0 });
        }
        let predicted_x = p.local().pos_x;
        let delta = DeltaSnapshot {
            tick: 3,
            ack_seq: 0,
            baseline_tick: 0,
            changed: vec![],
            removed: vec![],
        };
        p.reconcile(&apply_delta(&authoritative, &delta), delta.ack_seq);
        assert_eq!(p.local().pos_x, predicted_x, "pending inputs must not be replayed twice");
    }

    #[test]
    fn delta_overwrites_changed_and_clears_removed_players() {
        use exfil_protocol::DeltaSnapshot;

        let mut base = WorldState::new();
        base.spawn(0);
        base.spawn(1);
        base.spawn(2);
        let delta = DeltaSnapshot {
            tick: 9,
            ack_seq: 4,
            baseline_tick: 6,
            changed: vec![SnapPlayer { slot: 1, pos_x: 7, pos_y: 8, health: 40 }],
            removed: vec![2],
        };
        let w = apply_delta(&base, &delta);
        assert_eq!(w.tick, 9);
        assert_eq!(w.players[0].pos_x, base.players[0].pos_x); // unchanged: kept
        assert_eq!((w.players[1].pos_x, w.players[1].health), (Fixed(7), 40));
        assert!(!w.players[2].occupied);
    }

    #[test]
    fn remote_that_stops_moving_is_drawn_where_it_stopped() {
        use exfil_protocol::DeltaSnapshot;

        // Remote slot 1 walks right for two snapshots, then stops at x=51. The
        // following deltas omit it (unchanged), yet it must not keep sliding.
        let mut world = WorldState::new();
        world.spawn(0);
        let mut remotes: Vec<InterpBuffer> = (0..exfil_sim::world::MAX_PLAYERS)
            .map(|_| InterpBuffer::new())
            .collect();
        let frames = [
            (10, vec![SnapPlayer { slot: 1, pos_x: 41 << 16, pos_y: 0, health: 100 }]),
            (20, vec![SnapPlayer { slot: 1, pos_x: 51 << 16, pos_y: 0, health: 100 }]),
            (30, vec![]),
            (40, vec![]),
            (50, vec![]),
        ];
        for (tick, changed) in frames {
            let delta = DeltaSnapshot { tick, ack_seq: 0, baseline_tick: 0, changed, removed: vec![] };
            world = apply_delta(&world, &delta);
            push_remote_samples(&world, tick, 0, &mut remotes);
        }
        for render_tick in [30, 44, 50, 60] {
            assert_eq!(remotes[1].sample(render_tick).0, Fixed::from_int(51), "tick {render_tick}");
        }
    }
}
