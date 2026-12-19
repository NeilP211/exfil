//! Interpolation buffer: renders remote entities ~100ms in the past and
//! interpolates between received snapshots, extrapolating if a snapshot is late.

use exfil_sim::fixed::Fixed;

/// One timestamped position sample.
#[derive(Clone, Copy)]
struct Sample {
    tick: u32,
    x: Fixed,
    y: Fixed,
}

/// The number of recent samples kept per entity. ~1 second at 20 snapshots/s.
const HISTORY: usize = 24;

/// A bounded history of position samples for one remote entity, supporting
/// interpolation between samples and linear extrapolation past the newest.
pub struct InterpBuffer {
    samples: Vec<Sample>,
}

impl InterpBuffer {
    pub fn new() -> Self {
        InterpBuffer { samples: Vec::with_capacity(HISTORY) }
    }

    /// Record a position observed at `tick`. A tick that is not newer than the
    /// last sample (a repeated or late snapshot) is ignored, keeping the ticks
    /// strictly increasing as `lerp` requires.
    pub fn push(&mut self, tick: u32, x: Fixed, y: Fixed) {
        if self.samples.last().is_some_and(|s| tick <= s.tick) {
            return;
        }
        self.samples.push(Sample { tick, x, y });
        if self.samples.len() > HISTORY {
            self.samples.remove(0);
        }
    }

    /// Position to render at `render_tick`. Interpolates between the two
    /// bracketing samples; clamps to the oldest sample if `render_tick` is
    /// before all history; extrapolates linearly past the newest sample.
    pub fn sample(&self, render_tick: u32) -> (Fixed, Fixed) {
        match self.samples.len() {
            0 => (Fixed(0), Fixed(0)),
            1 => (self.samples[0].x, self.samples[0].y),
            _ => self.sample_multi(render_tick),
        }
    }

    fn sample_multi(&self, render_tick: u32) -> (Fixed, Fixed) {
        let first = self.samples[0];
        let last = self.samples[self.samples.len() - 1];
        if render_tick <= first.tick {
            return (first.x, first.y);
        }
        if render_tick >= last.tick {
            let prev = self.samples[self.samples.len() - 2];
            return lerp(prev, last, render_tick);
        }
        for pair in self.samples.windows(2) {
            let (a, b) = (pair[0], pair[1]);
            if render_tick >= a.tick && render_tick <= b.tick {
                return lerp(a, b, render_tick);
            }
        }
        (last.x, last.y)
    }
}

impl Default for InterpBuffer {
    fn default() -> Self {
        Self::new()
    }
}

/// Linear (extra)interpolation across the line through samples `a` and `b`,
/// evaluated at `tick`. `a.tick` must differ from `b.tick`.
fn lerp(a: Sample, b: Sample, tick: u32) -> (Fixed, Fixed) {
    let span = (b.tick - a.tick) as i64;
    let t = (tick as i64) - (a.tick as i64);
    let interp = |va: Fixed, vb: Fixed| -> Fixed {
        let d = (vb.0 - va.0) as i64;
        Fixed(va.0 + (d * t / span) as i32)
    };
    (interp(a.x, b.x), interp(a.y, b.y))
}
#[cfg(test)]
mod tests {
    use super::*;
    use exfil_sim::fixed::Fixed;

    #[test]
    fn sample_between_two_snapshots_interpolates() {
        let mut buf = InterpBuffer::new();
        buf.push(0, Fixed::from_int(0), Fixed::from_int(0));
        buf.push(64, Fixed::from_int(64), Fixed::from_int(0));
        let (x, _y) = buf.sample(32);
        assert_eq!(x, Fixed::from_int(32));
    }

    #[test]
    fn sample_at_a_snapshot_tick_is_exact() {
        let mut buf = InterpBuffer::new();
        buf.push(0, Fixed::from_int(0), Fixed::from_int(0));
        buf.push(64, Fixed::from_int(64), Fixed::from_int(0));
        let (x, _) = buf.sample(64);
        assert_eq!(x, Fixed::from_int(64));
    }

    #[test]
    fn sample_before_history_clamps_to_oldest() {
        let mut buf = InterpBuffer::new();
        buf.push(10, Fixed::from_int(5), Fixed::from_int(5));
        buf.push(20, Fixed::from_int(9), Fixed::from_int(5));
        let (x, _) = buf.sample(0);
        assert_eq!(x, Fixed::from_int(5));
    }

    #[test]
    fn sample_past_history_extrapolates_from_last_two() {
        let mut buf = InterpBuffer::new();
        buf.push(0, Fixed::from_int(0), Fixed::from_int(0));
        buf.push(64, Fixed::from_int(64), Fixed::from_int(0));
        let (x, _) = buf.sample(128);
        assert_eq!(x, Fixed::from_int(128));
    }

    #[test]
    fn repeated_or_late_snapshot_ticks_are_ignored() {
        // The 20Hz snapshot sender is not locked to the 64Hz loop, so two
        // snapshots can carry the same tick, and the latency slider can deliver
        // an older one late. Neither may break the strictly increasing history
        // (lerp divides by the tick span).
        let mut buf = InterpBuffer::new();
        buf.push(0, Fixed::from_int(0), Fixed::from_int(0));
        buf.push(64, Fixed::from_int(64), Fixed::from_int(0));
        buf.push(64, Fixed::from_int(64), Fixed::from_int(0)); // same tick again
        assert_eq!(buf.sample(128).0, Fixed::from_int(128));
        buf.push(32, Fixed::from_int(32), Fixed::from_int(0)); // older, arrived late
        assert_eq!(buf.sample(128).0, Fixed::from_int(128));
    }
}
