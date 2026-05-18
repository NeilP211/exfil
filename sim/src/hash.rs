//! FNV-1a hash of world state. See protocol/SIMULATION.md.

use crate::world::WorldState;

const FNV_OFFSET: u64 = 14695981039346656037;
const FNV_PRIME: u64 = 1099511628211;

struct Fnv1a(u64);

impl Fnv1a {
    fn new() -> Self {
        Fnv1a(FNV_OFFSET)
    }
    fn write(&mut self, bytes: &[u8]) {
        for &b in bytes {
            self.0 ^= b as u64;
            self.0 = self.0.wrapping_mul(FNV_PRIME);
        }
    }
}

/// Deterministic hash of a world state, per the simulation contract.
pub fn hash_world(w: &WorldState) -> u64 {
    let mut h = Fnv1a::new();
    h.write(&w.tick.to_le_bytes());
    for p in &w.players {
        h.write(&[p.occupied as u8]);
        h.write(&p.pos_x.0.to_le_bytes());
        h.write(&p.pos_y.0.to_le_bytes());
        h.write(&p.health.to_le_bytes());
    }
    h.0
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::world::WorldState;

    #[test]
    fn equal_worlds_hash_equal() {
        let a = WorldState::new();
        let b = WorldState::new();
        assert_eq!(hash_world(&a), hash_world(&b));
    }

    #[test]
    fn spawn_changes_hash() {
        let mut a = WorldState::new();
        let before = hash_world(&a);
        a.spawn(0);
        assert_ne!(hash_world(&a), before);
    }
}
