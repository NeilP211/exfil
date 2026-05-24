//! Exfil binary wire protocol — Rust codec. See protocol/PROTOCOL.md.
//! MUST match server/internal/protocol/protocol.go.

pub const PROTOCOL_VERSION: u8 = 1;

pub const TYPE_HELLO: u8 = 0x01;
pub const TYPE_WELCOME: u8 = 0x02;
pub const TYPE_INPUT: u8 = 0x10;
pub const TYPE_SNAPSHOT_ACK: u8 = 0x11;
pub const TYPE_SHOOT: u8 = 0x12;
pub const TYPE_PICKUP: u8 = 0x13;
pub const TYPE_SNAPSHOT: u8 = 0x20;
pub const TYPE_DELTA_SNAPSHOT: u8 = 0x21;
pub const TYPE_HIT: u8 = 0x22;
pub const TYPE_LOOT_STATE: u8 = 0x23;
pub const TYPE_INVENTORY_STATE: u8 = 0x24;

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

// --- SnapshotAck ---

pub fn encode_snapshot_ack(tick: u32) -> Vec<u8> {
    let mut b = vec![TYPE_SNAPSHOT_ACK];
    b.extend_from_slice(&tick.to_le_bytes());
    b
}

pub fn decode_snapshot_ack(b: &[u8]) -> Result<u32, DecodeError> {
    if b.len() != 5 || b[0] != TYPE_SNAPSHOT_ACK {
        return Err(DecodeError);
    }
    Ok(rd_u32(b, 1))
}

// --- DeltaSnapshot ---

#[derive(Clone, Debug, PartialEq, Eq)]
pub struct DeltaSnapshot {
    pub tick: u32,
    pub ack_seq: u32,
    pub baseline_tick: u32,
    pub changed: Vec<SnapPlayer>,
    pub removed: Vec<u8>,
}

pub fn encode_delta_snapshot(d: &DeltaSnapshot) -> Vec<u8> {
    let mut b = vec![TYPE_DELTA_SNAPSHOT];
    b.extend_from_slice(&d.tick.to_le_bytes());
    b.extend_from_slice(&d.ack_seq.to_le_bytes());
    b.extend_from_slice(&d.baseline_tick.to_le_bytes());
    b.push(d.changed.len() as u8);
    for p in &d.changed {
        b.push(p.slot);
        b.extend_from_slice(&p.pos_x.to_le_bytes());
        b.extend_from_slice(&p.pos_y.to_le_bytes());
        b.extend_from_slice(&p.health.to_le_bytes());
    }
    b.push(d.removed.len() as u8);
    b.extend_from_slice(&d.removed);
    b
}

pub fn decode_delta_snapshot(b: &[u8]) -> Result<DeltaSnapshot, DecodeError> {
    if b.len() < 14 || b[0] != TYPE_DELTA_SNAPSHOT {
        return Err(DecodeError);
    }
    let changed_count = b[13] as usize;
    let removed_off = 14 + 13 * changed_count;
    if b.len() < removed_off + 1 {
        return Err(DecodeError);
    }
    let removed_count = b[removed_off] as usize;
    if b.len() != removed_off + 1 + removed_count {
        return Err(DecodeError);
    }
    let mut changed = Vec::with_capacity(changed_count);
    for i in 0..changed_count {
        let off = 14 + 13 * i;
        changed.push(SnapPlayer {
            slot: b[off],
            pos_x: rd_u32(b, off + 1) as i32,
            pos_y: rd_u32(b, off + 5) as i32,
            health: rd_u32(b, off + 9) as i32,
        });
    }
    let removed = b[removed_off + 1..].to_vec();
    Ok(DeltaSnapshot {
        tick: rd_u32(b, 1),
        ack_seq: rd_u32(b, 5),
        baseline_tick: rd_u32(b, 9),
        changed,
        removed,
    })
}

// --- Shoot ---

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub struct Shoot {
    pub seq: u32,
    pub view_tick: u32,
    pub aim_x: i32,
    pub aim_y: i32,
    pub weapon: u8,
}

pub fn encode_shoot(s: Shoot) -> Vec<u8> {
    let mut b = vec![TYPE_SHOOT];
    b.extend_from_slice(&s.seq.to_le_bytes());
    b.extend_from_slice(&s.view_tick.to_le_bytes());
    b.extend_from_slice(&s.aim_x.to_le_bytes());
    b.extend_from_slice(&s.aim_y.to_le_bytes());
    b.push(s.weapon);
    b
}

pub fn decode_shoot(b: &[u8]) -> Result<Shoot, DecodeError> {
    if b.len() != 18 || b[0] != TYPE_SHOOT {
        return Err(DecodeError);
    }
    Ok(Shoot {
        seq: rd_u32(b, 1),
        view_tick: rd_u32(b, 5),
        aim_x: rd_u32(b, 9) as i32,
        aim_y: rd_u32(b, 13) as i32,
        weapon: b[17],
    })
}

// --- Hit ---

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub struct Hit {
    pub shooter: u8,
    pub target: u8,
    pub damage: i32,
    pub target_health: i32,
}

pub fn encode_hit(h: Hit) -> Vec<u8> {
    let mut b = vec![TYPE_HIT, h.shooter, h.target];
    b.extend_from_slice(&h.damage.to_le_bytes());
    b.extend_from_slice(&h.target_health.to_le_bytes());
    b
}

pub fn decode_hit(b: &[u8]) -> Result<Hit, DecodeError> {
    if b.len() != 11 || b[0] != TYPE_HIT {
        return Err(DecodeError);
    }
    Ok(Hit {
        shooter: b[1],
        target: b[2],
        damage: rd_u32(b, 3) as i32,
        target_health: rd_u32(b, 7) as i32,
    })
}

// --- Pickup ---

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub struct Pickup {
    pub seq: u32,
    pub item_id: u32,
}

pub fn encode_pickup(p: Pickup) -> Vec<u8> {
    let mut b = vec![TYPE_PICKUP];
    b.extend_from_slice(&p.seq.to_le_bytes());
    b.extend_from_slice(&p.item_id.to_le_bytes());
    b
}

pub fn decode_pickup(b: &[u8]) -> Result<Pickup, DecodeError> {
    if b.len() != 9 || b[0] != TYPE_PICKUP {
        return Err(DecodeError);
    }
    Ok(Pickup { seq: rd_u32(b, 1), item_id: rd_u32(b, 5) })
}

// --- LootState ---

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub struct LootEntry {
    pub id: u32,
    pub item_type: u8,
    pub pos_x: i32,
    pub pos_y: i32,
}

#[derive(Clone, Debug, PartialEq, Eq)]
pub struct LootState {
    pub items: Vec<LootEntry>,
}

pub fn encode_loot_state(s: &LootState) -> Vec<u8> {
    let mut b = vec![TYPE_LOOT_STATE, s.items.len() as u8];
    for it in &s.items {
        b.extend_from_slice(&it.id.to_le_bytes());
        b.push(it.item_type);
        b.extend_from_slice(&it.pos_x.to_le_bytes());
        b.extend_from_slice(&it.pos_y.to_le_bytes());
    }
    b
}

pub fn decode_loot_state(b: &[u8]) -> Result<LootState, DecodeError> {
    if b.len() < 2 || b[0] != TYPE_LOOT_STATE {
        return Err(DecodeError);
    }
    let count = b[1] as usize;
    if b.len() != 2 + 13 * count {
        return Err(DecodeError);
    }
    let mut items = Vec::with_capacity(count);
    for i in 0..count {
        let off = 2 + 13 * i;
        items.push(LootEntry {
            id: rd_u32(b, off),
            item_type: b[off + 4],
            pos_x: rd_u32(b, off + 5) as i32,
            pos_y: rd_u32(b, off + 9) as i32,
        });
    }
    Ok(LootState { items })
}

// --- InventoryState ---

#[derive(Clone, Debug, PartialEq, Eq)]
pub struct InventoryState {
    pub items: Vec<u8>,
}

pub fn encode_inventory_state(s: &InventoryState) -> Vec<u8> {
    let mut b = vec![TYPE_INVENTORY_STATE, s.items.len() as u8];
    b.extend_from_slice(&s.items);
    b
}

pub fn decode_inventory_state(b: &[u8]) -> Result<InventoryState, DecodeError> {
    if b.len() < 2 || b[0] != TYPE_INVENTORY_STATE {
        return Err(DecodeError);
    }
    let count = b[1] as usize;
    if b.len() != 2 + count {
        return Err(DecodeError);
    }
    Ok(InventoryState { items: b[2..].to_vec() })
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

    #[test]
    fn delta_snapshot_round_trip() {
        let d = DeltaSnapshot {
            tick: 50,
            ack_seq: 9,
            baseline_tick: 40,
            changed: vec![SnapPlayer { slot: 1, pos_x: 10, pos_y: 20, health: 90 }],
            removed: vec![3, 5],
        };
        assert_eq!(decode_delta_snapshot(&encode_delta_snapshot(&d)).unwrap(), d);
    }

    #[test]
    fn snapshot_ack_round_trip() {
        assert_eq!(decode_snapshot_ack(&encode_snapshot_ack(777)).unwrap(), 777);
    }

    #[test]
    fn shoot_round_trip() {
        let s = Shoot { seq: 8, view_tick: 100, aim_x: 65536, aim_y: -65536, weapon: 3 };
        assert_eq!(decode_shoot(&encode_shoot(s)).unwrap(), s);
    }

    #[test]
    fn hit_round_trip() {
        let h = Hit { shooter: 1, target: 4, damage: 25, target_health: 75 };
        assert_eq!(decode_hit(&encode_hit(h)).unwrap(), h);
    }

    #[test]
    fn pickup_round_trip() {
        let p = Pickup { seq: 12, item_id: 7 };
        assert_eq!(decode_pickup(&encode_pickup(p)).unwrap(), p);
    }

    #[test]
    fn loot_state_round_trip() {
        let ls = LootState {
            items: vec![
                LootEntry { id: 1, item_type: 2, pos_x: 100, pos_y: -50 },
                LootEntry { id: 9, item_type: 1, pos_x: 7, pos_y: 8 },
            ],
        };
        assert_eq!(decode_loot_state(&encode_loot_state(&ls)).unwrap(), ls);
    }

    #[test]
    fn inventory_state_round_trip() {
        let is = InventoryState { items: vec![1, 3, 3, 2] };
        assert_eq!(decode_inventory_state(&encode_inventory_state(&is)).unwrap(), is);
    }
}
