// Exfil binary wire protocol — TypeScript codec. Mirrors protocol/PROTOCOL.md.

export const TYPE_HELLO = 0x01;
export const TYPE_WELCOME = 0x02;
export const TYPE_INPUT = 0x10;
export const TYPE_SNAPSHOT_ACK = 0x11;
export const TYPE_SHOOT = 0x12;
export const TYPE_PICKUP = 0x13;
export const TYPE_DELTA_SNAPSHOT = 0x21;
export const TYPE_HIT = 0x22;
export const TYPE_LOOT_STATE = 0x23;
export const TYPE_INVENTORY_STATE = 0x24;
export const TYPE_SCAV_STATE = 0x25;
export const TYPE_SHOT_EVENTS = 0x26;
export const TYPE_EXTRACTING = 0x27;

/** ShooterKind values inside a ShotEvents frame. */
export const SHOOTER_PLAYER = 0;
export const SHOOTER_SCAV = 1;

export const PROTOCOL_VERSION = 1;

/** The leading message-type byte of a frame, or 0 if empty. */
export function messageType(frame: Uint8Array): number {
  return frame.length === 0 ? 0 : frame[0];
}

// --- client -> server ---

export function encodeHello(): Uint8Array {
  return new Uint8Array([TYPE_HELLO, PROTOCOL_VERSION]);
}

export function encodeInput(seq: number, moveX: number, moveY: number): Uint8Array {
  const b = new Uint8Array(7);
  const dv = new DataView(b.buffer);
  b[0] = TYPE_INPUT;
  dv.setUint32(1, seq, true);
  dv.setInt8(5, moveX);
  dv.setInt8(6, moveY);
  return b;
}

export function encodeSnapshotAck(tick: number): Uint8Array {
  const b = new Uint8Array(5);
  new DataView(b.buffer).setUint32(1, tick, true);
  b[0] = TYPE_SNAPSHOT_ACK;
  return b;
}

export function encodeShoot(
  seq: number, viewTick: number, aimX: number, aimY: number, weapon: number,
): Uint8Array {
  const b = new Uint8Array(18);
  const dv = new DataView(b.buffer);
  b[0] = TYPE_SHOOT;
  dv.setUint32(1, seq, true);
  dv.setUint32(5, viewTick, true);
  dv.setInt32(9, aimX, true);
  dv.setInt32(13, aimY, true);
  b[17] = weapon;
  return b;
}

export function encodePickup(seq: number, itemId: number): Uint8Array {
  const b = new Uint8Array(9);
  const dv = new DataView(b.buffer);
  b[0] = TYPE_PICKUP;
  dv.setUint32(1, seq, true);
  dv.setUint32(5, itemId, true);
  return b;
}

// --- server -> client ---

export interface Welcome {
  slot: number;
  tick: number;
}

export function decodeWelcome(frame: Uint8Array): Welcome {
  const dv = new DataView(frame.buffer, frame.byteOffset, frame.byteLength);
  return { slot: frame[1], tick: dv.getUint32(2, true) };
}

export interface SnapPlayer {
  slot: number;
  posX: number;
  posY: number;
  health: number;
}

export interface DeltaSnapshot {
  tick: number;
  ackSeq: number;
  baselineTick: number;
  changed: SnapPlayer[];
  removed: number[];
}

export function decodeDeltaSnapshot(frame: Uint8Array): DeltaSnapshot {
  const dv = new DataView(frame.buffer, frame.byteOffset, frame.byteLength);
  const changedCount = frame[13];
  const changed: SnapPlayer[] = [];
  for (let i = 0; i < changedCount; i++) {
    const o = 14 + 13 * i;
    changed.push({
      slot: frame[o],
      posX: dv.getInt32(o + 1, true),
      posY: dv.getInt32(o + 5, true),
      health: dv.getInt32(o + 9, true),
    });
  }
  const removedOff = 14 + 13 * changedCount;
  const removedCount = frame[removedOff];
  const removed: number[] = [];
  for (let i = 0; i < removedCount; i++) {
    removed.push(frame[removedOff + 1 + i]);
  }
  return {
    tick: dv.getUint32(1, true),
    ackSeq: dv.getUint32(5, true),
    baselineTick: dv.getUint32(9, true),
    changed,
    removed,
  };
}

export interface Hit {
  shooter: number;
  target: number;
  damage: number;
  targetHealth: number;
}

export function decodeHit(frame: Uint8Array): Hit {
  const dv = new DataView(frame.buffer, frame.byteOffset, frame.byteLength);
  return {
    shooter: frame[1],
    target: frame[2],
    damage: dv.getInt32(3, true),
    targetHealth: dv.getInt32(7, true),
  };
}

export interface ExtractionState {
  /** 0..1 fraction of the extraction hold completed. */
  progress: number;
  /** True once the player has fully extracted. */
  done: boolean;
}

export function decodeExtractionState(frame: Uint8Array): ExtractionState {
  return { progress: frame[1] / 255, done: frame[2] === 1 };
}

export interface LootEntry {
  id: number;
  itemType: number;
  posX: number;
  posY: number;
}

export function decodeLootState(frame: Uint8Array): LootEntry[] {
  const dv = new DataView(frame.buffer, frame.byteOffset, frame.byteLength);
  const count = frame[1];
  const items: LootEntry[] = [];
  for (let i = 0; i < count; i++) {
    const o = 2 + 13 * i;
    items.push({
      id: dv.getUint32(o, true),
      itemType: frame[o + 4],
      posX: dv.getInt32(o + 5, true),
      posY: dv.getInt32(o + 9, true),
    });
  }
  return items;
}

export function decodeInventoryState(frame: Uint8Array): number[] {
  const count = frame[1];
  return Array.from(frame.slice(2, 2 + count));
}

export interface ScavEntry {
  id: number;
  posX: number;
  posY: number;
  health: number;
  /** Facing angle quantized to 0..255 (↦ 0..2π). */
  heading: number;
}

/**
 * Decode a ScavState frame:
 * `[0x25][count]` then `count` × `[id u32][posX i32][posY i32][health i32][heading u8]`,
 * 17 bytes each, little-endian.
 */
export function decodeScavState(frame: Uint8Array): ScavEntry[] {
  const dv = new DataView(frame.buffer, frame.byteOffset, frame.byteLength);
  const count = frame[1];
  const scavs: ScavEntry[] = [];
  for (let i = 0; i < count; i++) {
    const o = 2 + 17 * i;
    scavs.push({
      id: dv.getUint32(o, true),
      posX: dv.getInt32(o + 4, true),
      posY: dv.getInt32(o + 8, true),
      health: dv.getInt32(o + 12, true),
      heading: frame[o + 16],
    });
  }
  return scavs;
}

export interface ShotEvent {
  fromX: number;
  fromY: number;
  toX: number;
  toY: number;
  /** SHOOTER_PLAYER or SHOOTER_SCAV. */
  shooterKind: number;
}

/**
 * Decode a ShotEvents frame:
 * `[0x26][count]` then `count` × `[fromX i32][fromY i32][toX i32][toY i32][kind u8]`,
 * 17 bytes each, little-endian. Coordinates are raw Q16.16 world units.
 */
export function decodeShotEvents(frame: Uint8Array): ShotEvent[] {
  const dv = new DataView(frame.buffer, frame.byteOffset, frame.byteLength);
  const count = frame[1];
  const shots: ShotEvent[] = [];
  for (let i = 0; i < count; i++) {
    const o = 2 + 17 * i;
    shots.push({
      fromX: dv.getInt32(o, true),
      fromY: dv.getInt32(o + 4, true),
      toX: dv.getInt32(o + 8, true),
      toY: dv.getInt32(o + 12, true),
      shooterKind: frame[o + 16],
    });
  }
  return shots;
}
