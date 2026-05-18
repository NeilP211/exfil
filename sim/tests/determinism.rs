//! Replaying the same input stream must produce identical per-tick hashes.

use exfil_sim::hash::hash_world;
use exfil_sim::rng::Pcg32;
use exfil_sim::step::step;
use exfil_sim::world::{PlayerInput, WorldState, MAX_PLAYERS};

/// Build a pseudo-random but deterministic input stream of `ticks` frames.
fn input_stream(seed: u64, ticks: usize) -> Vec<[PlayerInput; MAX_PLAYERS]> {
    let mut rng = Pcg32::seeded(seed);
    let mut frames = Vec::with_capacity(ticks);
    for _ in 0..ticks {
        let mut frame = [PlayerInput::default(); MAX_PLAYERS];
        for slot in frame.iter_mut() {
            slot.move_x = (rng.next_u32() % 3) as i8 - 1;
            slot.move_y = (rng.next_u32() % 3) as i8 - 1;
        }
        frames.push(frame);
    }
    frames
}

fn run(stream: &[[PlayerInput; MAX_PLAYERS]]) -> Vec<u64> {
    let mut w = WorldState::new();
    for slot in 0..MAX_PLAYERS {
        w.spawn(slot);
    }
    let mut hashes = Vec::with_capacity(stream.len());
    for frame in stream {
        step(&mut w, frame);
        hashes.push(hash_world(&w));
    }
    hashes
}

#[test]
fn replay_is_identical() {
    let stream = input_stream(0xC0FFEE, 4096);
    let first = run(&stream);
    for _ in 0..10 {
        assert_eq!(run(&stream), first);
    }
}
