//! Conversions between wire types and simulation types.

use exfil_protocol::Snapshot;
use exfil_sim::fixed::Fixed;
use exfil_sim::world::WorldState;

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
}
