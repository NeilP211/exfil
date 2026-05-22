# Exfil Wire Protocol

`PROTOCOL_VERSION = 1`. All multi-byte integers are **little-endian**.
Every message is a single WebSocket binary frame: `[type:u8][payload...]`.

## Message types

| Value | Name        | Direction        |
|-------|-------------|------------------|
| 0x01  | Hello       | client -> server |
| 0x02  | Welcome     | server -> client |
| 0x10  | Input       | client -> server |
| 0x20  | Snapshot    | server -> client |

## Hello (0x01)

`[type:u8=0x01][protocol_version:u8]`

## Welcome (0x02)

`[type:u8=0x02][slot:u8][tick:u32]` — the slot assigned to this client and
the server's current tick.

## Input (0x10)

`[type:u8=0x10][seq:u32][move_x:i8][move_y:i8]` — `move_x`/`move_y` each in
`{-1,0,+1}`.

## Snapshot (0x20)

`[type:u8=0x20][tick:u32][ack_seq:u32][player_count:u8]` followed by
`player_count` player records, each:
`[slot:u8][pos_x:i32][pos_y:i32][health:i32]`.

`ack_seq` is the highest Input `seq` the server has consumed from this client.
Phase 3 sends full snapshots; delta compression arrives in Plan 2.

## SnapshotAck (0x11) — client -> server

`[type:u8=0x11][tick:u32]` — tells the server the newest snapshot tick the
client has fully received. The server uses it as the delta baseline.

## DeltaSnapshot (0x21) — server -> client

`[type:u8=0x21][tick:u32][ack_seq:u32][baseline_tick:u32][changed_count:u8]`
followed by `changed_count` player records (`[slot:u8][pos_x:i32][pos_y:i32]
[health:i32]`), then `[removed_count:u8]` followed by `removed_count` ×
`[slot:u8]`.

A player is "changed" if it is occupied now and either absent from the
baseline or different from it. A player is "removed" if it was occupied in the
baseline and is not occupied now. `baseline_tick = 0xFFFFFFFF` means the delta
is against the empty world (a full snapshot in delta form).

## Shoot (0x12) — client -> server

`[type:u8=0x12][seq:u32][view_tick:u32][aim_x:i32][aim_y:i32]` — `view_tick` is
the tick the client was rendering when it fired (used to rewind the world);
`aim_x,aim_y` is the (un-normalised) aim direction in Q16.16.

## Hit (0x22) — server -> client

`[type:u8=0x22][shooter:u8][target:u8][damage:i32][target_health:i32]` — the
server's authoritative outcome of a validated shot.

## Pickup (0x13) — client -> server

`[type:u8=0x13][seq:u32][item_id:u32]` — a request to pick up the loot item
with the given id.

## LootState (0x23) — server -> client

`[type:u8=0x23][count:u8]` followed by `count` items, each
`[id:u32][item_type:u8][pos_x:i32][pos_y:i32]` — the loot still on the ground.

## InventoryState (0x24) — server -> client

`[type:u8=0x24][count:u8]` followed by `count` × `[item_type:u8]` — the item
types the receiving player currently holds.

## ScavState (0x25) — server -> client

`[type:u8=0x25][count:u8]` followed by `count` × `[id:u32][pos_x:i32]
[pos_y:i32][health:i32]` — the living AI scavs.
