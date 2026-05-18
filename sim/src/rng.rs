//! PCG32 deterministic RNG. See protocol/SIMULATION.md.

const MULT: u64 = 6364136223846793005;
const INC: u64 = 1442695040888963407;

/// PCG32 (XSH-RR 64->32). Deterministic across platforms.
#[derive(Clone, Debug)]
pub struct Pcg32 {
    state: u64,
}

impl Pcg32 {
    pub fn seeded(seed: u64) -> Self {
        let mut r = Pcg32 { state: 0 };
        r.step();
        r.state = r.state.wrapping_add(seed);
        r.step();
        r
    }

    fn step(&mut self) {
        self.state = self.state.wrapping_mul(MULT).wrapping_add(INC);
    }

    pub fn next_u32(&mut self) -> u32 {
        let old = self.state;
        self.step();
        let xorshifted = (((old >> 18) ^ old) >> 27) as u32;
        let rot = (old >> 59) as u32;
        xorshifted.rotate_right(rot)
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn same_seed_same_sequence() {
        let mut a = Pcg32::seeded(42);
        let mut b = Pcg32::seeded(42);
        for _ in 0..100 {
            assert_eq!(a.next_u32(), b.next_u32());
        }
    }

    #[test]
    fn different_seed_diverges() {
        let mut a = Pcg32::seeded(1);
        let mut b = Pcg32::seeded(2);
        assert_ne!(a.next_u32(), b.next_u32());
    }

    #[test]
    fn next_u32_advances_state() {
        let mut r = Pcg32::seeded(7);
        let first = r.next_u32();
        let second = r.next_u32();
        assert_ne!(first, second);
    }
}
