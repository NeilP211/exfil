//! `wasm-bindgen` facade exposing the client netcode to JavaScript.
//! Compiled only for the wasm32 target.

use wasm_bindgen::prelude::*;

use exfil_protocol::{decode_delta_snapshot, SnapPlayer, Snapshot};
use exfil_sim::fixed::Fixed;
use exfil_sim::world::{PlayerInput, WorldState};

use crate::interp::InterpBuffer;
use crate::predict::Predictor;

/// One unit in whole-number world coordinates, as the renderer wants them.
fn to_units(f: Fixed) -> f64 {
    f.0 as f64 / 65536.0
}

/// GameClient is the JavaScript-facing handle to the client netcode: it
/// predicts the local player, reconciles against authoritative snapshots, and
/// interpolates remote players.
#[wasm_bindgen]
pub struct GameClient {
    predictor: Predictor,
    remotes: Vec<InterpBuffer>,
    latest_tick: u32,
}

#[wasm_bindgen]
impl GameClient {
    /// Create a client for `local_slot` (the slot the server's Welcome gave).
    #[wasm_bindgen(constructor)]
    pub fn new(local_slot: usize) -> GameClient {
        let mut world = WorldState::new();
        world.spawn(local_slot);
        let remotes = (0..exfil_sim::world::MAX_PLAYERS)
            .map(|_| InterpBuffer::new())
            .collect();
        GameClient {
            predictor: Predictor::new(local_slot, world),
            remotes,
            latest_tick: 0,
        }
    }

    /// Apply a local input, returning the input's sequence number to send.
    pub fn predict(&mut self, move_x: i8, move_y: i8) -> u32 {
        self.predictor.predict(PlayerInput { move_x, move_y })
    }

    /// Feed an authoritative delta-snapshot frame (raw protocol bytes). It is
    /// reconciled into the prediction and pushed into the remote interpolation
    /// buffers. Returns false if the frame could not be decoded.
    pub fn apply_snapshot(&mut self, frame: &[u8]) -> bool {
        let delta = match decode_delta_snapshot(frame) {
            Ok(d) => d,
            Err(_) => return false,
        };
        // Phase 14 reconciles against the changed players in the delta as a
        // full authoritative view; slots absent from the delta keep their
        // last-known state in the predicted world.
        let mut world = self.predictor.predicted_world().clone();
        world.tick = delta.tick;
        for p in &delta.changed {
            let s = p.slot as usize;
            world.players[s].occupied = true;
            world.players[s].pos_x = Fixed(p.pos_x);
            world.players[s].pos_y = Fixed(p.pos_y);
            world.players[s].health = p.health;
        }
        for &slot in &delta.removed {
            world.players[slot as usize].occupied = false;
        }
        self.predictor.reconcile(&world, delta.ack_seq);
        self.latest_tick = delta.tick;
        for p in &delta.changed {
            let s = p.slot as usize;
            if s != self.predictor.local_slot() {
                self.remotes[s].push(delta.tick, Fixed(p.pos_x), Fixed(p.pos_y));
            }
        }
        true
    }

    /// The predicted local player's X position, in world units.
    pub fn local_x(&self) -> f64 {
        to_units(self.predictor.local().pos_x)
    }

    /// The predicted local player's Y position, in world units.
    pub fn local_y(&self) -> f64 {
        to_units(self.predictor.local().pos_y)
    }

    /// An interpolated remote player's X position at the given render tick.
    pub fn remote_x(&self, slot: usize, render_tick: u32) -> f64 {
        to_units(self.remotes[slot].sample(render_tick).0)
    }

    /// An interpolated remote player's Y position at the given render tick.
    pub fn remote_y(&self, slot: usize, render_tick: u32) -> f64 {
        to_units(self.remotes[slot].sample(render_tick).1)
    }

    /// The most recent authoritative tick the client has applied.
    pub fn latest_tick(&self) -> u32 {
        self.latest_tick
    }

    /// The most recent reconciliation correction distance, in world units —
    /// a live prediction-error signal for the diagnostics overlay.
    pub fn last_correction(&self) -> f64 {
        to_units(self.predictor.last_correction())
    }

    /// Number of inputs still awaiting server acknowledgement.
    pub fn pending_inputs(&self) -> usize {
        self.predictor.pending_len()
    }
}

// Silence unused-import warnings on the rare native build of this file.
#[allow(dead_code)]
fn _unused(_: SnapPlayer, _: Snapshot) {}
