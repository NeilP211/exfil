//! Exfil binary wire protocol — Rust codec. See protocol/PROTOCOL.md.
//! MUST match server/internal/protocol/protocol.go.

pub const PROTOCOL_VERSION: u8 = 1;

pub const TYPE_HELLO: u8 = 0x01;
pub const TYPE_WELCOME: u8 = 0x02;
pub const TYPE_INPUT: u8 = 0x10;
pub const TYPE_SNAPSHOT: u8 = 0x20;

#[derive(Debug, PartialEq, Eq)]
pub struct DecodeError;

fn rd_u32(b: &[u8], off: usize) -> u32 {
    u32::from_le_bytes([b[off], b[off + 1], b[off + 2], b[off + 3]])
}

// --- Hello ---

pub fn encode_hello() -> Vec<u8> {
    vec![TYPE_HELLO, PROTOCOL_VERSION]
}

pub fn decode_hello(b: &[u8]) -> Result<u8, DecodeError> {
    if b.len() != 2 || b[0] != TYPE_HELLO {
        return Err(DecodeError);
    }
    Ok(b[1])
}

// --- Welcome ---

pub fn encode_welcome(slot: u8, tick: u32) -> Vec<u8> {
    let mut b = vec![TYPE_WELCOME, slot];
    b.extend_from_slice(&tick.to_le_bytes());
    b
}

pub fn decode_welcome(b: &[u8]) -> Result<(u8, u32), DecodeError> {
    if b.len() != 6 || b[0] != TYPE_WELCOME {
        return Err(DecodeError);
    }
    Ok((b[1], rd_u32(b, 2)))
}

// --- Input ---

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub struct Input {
    pub seq: u32,
    pub move_x: i8,
    pub move_y: i8,
}

pub fn encode_input(i: Input) -> Vec<u8> {
    let mut b = vec![TYPE_INPUT];
    b.extend_from_slice(&i.seq.to_le_bytes());
    b.push(i.move_x as u8);
    b.push(i.move_y as u8);
    b
}

pub fn decode_input(b: &[u8]) -> Result<Input, DecodeError> {
    if b.len() != 7 || b[0] != TYPE_INPUT {
        return Err(DecodeError);
    }
    Ok(Input {
        seq: rd_u32(b, 1),
        move_x: b[5] as i8,
        move_y: b[6] as i8,
    })
}

// --- Snapshot ---

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub struct SnapPlayer {
    pub slot: u8,
    pub pos_x: i32,
    pub pos_y: i32,
    pub health: i32,
}

#[derive(Clone, Debug, PartialEq, Eq)]
pub struct Snapshot {
    pub tick: u32,
    pub ack_seq: u32,
    pub players: Vec<SnapPlayer>,
}

pub fn encode_snapshot(s: &Snapshot) -> Vec<u8> {
    let mut b = vec![TYPE_SNAPSHOT];
    b.extend_from_slice(&s.tick.to_le_bytes());
    b.extend_from_slice(&s.ack_seq.to_le_bytes());
    b.push(s.players.len() as u8);
    for p in &s.players {
        b.push(p.slot);
        b.extend_from_slice(&p.pos_x.to_le_bytes());
        b.extend_from_slice(&p.pos_y.to_le_bytes());
        b.extend_from_slice(&p.health.to_le_bytes());
    }
    b
}

pub fn decode_snapshot(b: &[u8]) -> Result<Snapshot, DecodeError> {
    if b.len() < 10 || b[0] != TYPE_SNAPSHOT {
        return Err(DecodeError);
    }
    let count = b[9] as usize;
    if b.len() != 10 + 13 * count {
        return Err(DecodeError);
    }
    let mut players = Vec::with_capacity(count);
    for i in 0..count {
        let off = 10 + 13 * i;
        players.push(SnapPlayer {
            slot: b[off],
            pos_x: rd_u32(b, off + 1) as i32,
            pos_y: rd_u32(b, off + 5) as i32,
            health: rd_u32(b, off + 9) as i32,
        });
    }
    Ok(Snapshot { tick: rd_u32(b, 1), ack_seq: rd_u32(b, 5), players })
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn hello_round_trip() {
        assert_eq!(decode_hello(&encode_hello()).unwrap(), PROTOCOL_VERSION);
    }

    #[test]
    fn input_round_trip() {
        let i = Input { seq: 4242, move_x: 1, move_y: -1 };
        assert_eq!(decode_input(&encode_input(i)).unwrap(), i);
    }

    #[test]
    fn snapshot_round_trip() {
        let s = Snapshot {
            tick: 99,
            ack_seq: 7,
            players: vec![
                SnapPlayer { slot: 0, pos_x: 100, pos_y: -200, health: 100 },
                SnapPlayer { slot: 3, pos_x: 5, pos_y: 6, health: 42 },
            ],
        };
        assert_eq!(decode_snapshot(&encode_snapshot(&s)).unwrap(), s);
    }

    #[test]
    fn decode_rejects_wrong_type() {
        assert!(decode_input(&[0x99]).is_err());
    }
}
