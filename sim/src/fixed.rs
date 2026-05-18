//! Q16.16 fixed-point arithmetic. See protocol/SIMULATION.md.

pub const FRAC_BITS: u32 = 16;
pub const ONE: i32 = 1 << FRAC_BITS;

/// A Q16.16 signed fixed-point number.
#[derive(Clone, Copy, PartialEq, Eq, PartialOrd, Ord, Debug, Default)]
pub struct Fixed(pub i32);

impl Fixed {
    pub const fn from_int(n: i32) -> Self {
        Fixed(n << FRAC_BITS)
    }
    pub const fn to_int(self) -> i32 {
        self.0 >> FRAC_BITS
    }
    #[allow(clippy::should_implement_trait)]
    pub fn add(self, o: Fixed) -> Fixed {
        Fixed(self.0.wrapping_add(o.0))
    }
    #[allow(clippy::should_implement_trait)]
    pub fn sub(self, o: Fixed) -> Fixed {
        Fixed(self.0.wrapping_sub(o.0))
    }
    #[allow(clippy::should_implement_trait)]
    pub fn mul(self, o: Fixed) -> Fixed {
        Fixed(((self.0 as i64 * o.0 as i64) >> FRAC_BITS) as i32)
    }
    #[allow(clippy::should_implement_trait)]
    pub fn div(self, o: Fixed) -> Fixed {
        Fixed((((self.0 as i64) << FRAC_BITS) / o.0 as i64) as i32)
    }
    pub fn clamp_to(self, lo: Fixed, hi: Fixed) -> Fixed {
        Fixed(self.0.clamp(lo.0, hi.0))
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn from_int_and_back() {
        assert_eq!(Fixed::from_int(3).to_int(), 3);
        assert_eq!(Fixed::from_int(-7).to_int(), -7);
    }

    #[test]
    fn mul_truncates_toward_zero() {
        // 1.5 * 1.5 = 2.25 -> raw 0x2_4000
        let a = Fixed(0x1_8000);
        assert_eq!((a.mul(a)).0, 0x2_4000);
    }

    #[test]
    fn div_inverts_mul() {
        let six = Fixed::from_int(6);
        let two = Fixed::from_int(2);
        assert_eq!(six.div(two).to_int(), 3);
    }
}
