//! Prints protocol/corpus/sim_trace.json: deterministic spawn positions, an
//! input stream, and the per-tick world hashes the Rust sim produces. The Go
//! sim must reproduce them exactly.
//!
//! Spawns are placed just outside the map walls so the random-walk trace
//! repeatedly drives players into wall collision — this makes the conformance
//! corpus actually exercise cross-language wall-collision agreement.

use exfil_sim::fixed::Fixed;
use exfil_sim::hash::hash_world;
use exfil_sim::rng::Pcg32;
use exfil_sim::step::step;
use exfil_sim::world::{PlayerInput, PlayerState, WorldState, MAX_PLAYERS};

/// Starting positions, in whole units, each just outside a map wall (see
/// protocol/SIMULATION.md, SIM_VERSION 3) so a random walk keeps colliding.
const SPAWNS: [(i32, i32); MAX_PLAYERS] = [
    (48, 70),  // left of W1   [50,50,58,92]
    (60, 48),  // above W2     [50,50,92,58]
    (140, 70), // left of W3   [142,50,150,92]
    (140, 48), // above W4     [108,50,150,58]
    (48, 130), // left of W5   [50,108,58,150]
    (60, 152), // below W6     [50,142,92,150]
];

fn main() {
    const TICKS: usize = 2000;
    let seed: u64 = 0x5EED_1234_ABCD_0001;

    let mut rng = Pcg32::seeded(seed);
    let mut world = WorldState::new();
    for (s, &(x, y)) in SPAWNS.iter().enumerate() {
        world.players[s] = PlayerState {
            occupied: true,
            pos_x: Fixed::from_int(x),
            pos_y: Fixed::from_int(y),
            health: 100,
        };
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
    let spawn_strs: Vec<String> =
        SPAWNS.iter().map(|(x, y)| format!("[{x},{y}]")).collect();
    out.push_str(&format!("  \"spawns\": [{}],\n", spawn_strs.join(",")));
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
