//! Prints protocol/corpus/sim_trace.json: a deterministic input stream and the
//! per-tick world hashes the Rust sim produces. The Go sim must reproduce them.

use exfil_sim::hash::hash_world;
use exfil_sim::rng::Pcg32;
use exfil_sim::step::step;
use exfil_sim::world::{PlayerInput, WorldState, MAX_PLAYERS};

fn main() {
    const TICKS: usize = 2000;
    let seed: u64 = 0x5EED_1234_ABCD_0001;

    let mut rng = Pcg32::seeded(seed);
    let mut world = WorldState::new();
    for s in 0..MAX_PLAYERS {
        world.spawn(s);
    }

    let mut frames: Vec<[(i8, i8); MAX_PLAYERS]> = Vec::with_capacity(TICKS);
    let mut hashes: Vec<u64> = Vec::with_capacity(TICKS);

    for _ in 0..TICKS {
        let mut inputs = [PlayerInput::default(); MAX_PLAYERS];
        let mut frame = [(0i8, 0i8); MAX_PLAYERS];
        for s in 0..MAX_PLAYERS {
            let mx = (rng.next_u32() % 3) as i8 - 1;
            let my = (rng.next_u32() % 3) as i8 - 1;
            inputs[s] = PlayerInput { move_x: mx, move_y: my };
            frame[s] = (mx, my);
        }
        step(&mut world, &inputs);
        frames.push(frame);
        hashes.push(hash_world(&world));
    }

    let mut out = String::from("{\n");
    out.push_str(&format!("  \"seed\": {seed},\n"));
    out.push_str(&format!("  \"ticks\": {TICKS},\n"));
    out.push_str("  \"frames\": [\n");
    for (i, f) in frames.iter().enumerate() {
        let pairs: Vec<String> =
            f.iter().map(|(x, y)| format!("[{x},{y}]")).collect();
        let comma = if i + 1 < frames.len() { "," } else { "" };
        out.push_str(&format!("    [{}]{}\n", pairs.join(","), comma));
    }
    out.push_str("  ],\n  \"hashes\": [\n");
    for (i, h) in hashes.iter().enumerate() {
        let comma = if i + 1 < hashes.len() { "," } else { "" };
        out.push_str(&format!("    {h}{comma}\n"));
    }
    out.push_str("  ]\n}\n");

    print!("{out}");
}
