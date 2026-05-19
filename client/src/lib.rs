//! Exfil client netcode: prediction, reconciliation, interpolation.
//! Reuses the deterministic `exfil-sim` core so client prediction and the
//! authoritative server agree.

pub mod interp;
pub mod net;
pub mod predict;

#[cfg(target_arch = "wasm32")]
pub mod wasm;
