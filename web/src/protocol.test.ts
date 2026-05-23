import { describe, expect, it } from "vitest";
import {
  encodeHello,
  encodeInput,
  encodeSnapshotAck,
  decodeWelcome,
  decodeDeltaSnapshot,
  decodeScavState,
  decodeShotEvents,
  messageType,
  TYPE_DELTA_SNAPSHOT,
} from "./protocol";

describe("protocol", () => {
  it("encodes Hello", () => {
    expect(Array.from(encodeHello())).toEqual([0x01, 0x01]);
  });

  it("round-trips an Input through encode", () => {
    const b = encodeInput(4242, 1, -1);
    expect(b.length).toBe(7);
    expect(b[0]).toBe(0x10);
  });

  it("encodes a SnapshotAck", () => {
    const b = encodeSnapshotAck(99);
    expect(b.length).toBe(5);
    expect(b[0]).toBe(0x11);
  });

  it("decodes a Welcome", () => {
    // type=0x02, slot=2, tick=99 (LE)
    const w = decodeWelcome(new Uint8Array([0x02, 2, 99, 0, 0, 0]));
    expect(w).toEqual({ slot: 2, tick: 99 });
  });

  it("decodes a DeltaSnapshot with one changed player", () => {
    // type, tick=5, ack=3, baseline=0xFFFFFFFF, changed=1, [slot0,x=100,y=200,hp=80], removed=0
    const buf = new Uint8Array([
      0x21, 5, 0, 0, 0, 3, 0, 0, 0, 0xff, 0xff, 0xff, 0xff, 1,
      0, 100, 0, 0, 0, 200, 0, 0, 0, 80, 0, 0, 0, 0,
    ]);
    const d = decodeDeltaSnapshot(buf);
    expect(d.tick).toBe(5);
    expect(d.ackSeq).toBe(3);
    expect(d.changed).toHaveLength(1);
    expect(d.changed[0]).toEqual({ slot: 0, posX: 100, posY: 200, health: 80 });
    expect(d.removed).toEqual([]);
  });

  it("reads the message type byte", () => {
    expect(messageType(new Uint8Array([0x21, 0]))).toBe(TYPE_DELTA_SNAPSHOT);
  });

  it("decodes a ScavState with two scavs", () => {
    // type=0x25, count=2, then per scav (17 bytes):
    //   id u32, posX i32, posY i32, health i32, heading u8 (LE).
    // scav 1: id=1, posX=100, posY=-50, health=50, heading=0
    // scav 2: id=4, posX=7,   posY=8,   health=25, heading=200
    const buf = new Uint8Array([
      0x25, 2,
      1, 0, 0, 0, 100, 0, 0, 0, 0xce, 0xff, 0xff, 0xff, 50, 0, 0, 0, 0,
      4, 0, 0, 0, 7, 0, 0, 0, 8, 0, 0, 0, 25, 0, 0, 0, 200,
    ]);
    const scavs = decodeScavState(buf);
    expect(scavs).toHaveLength(2);
    expect(scavs[0]).toEqual({ id: 1, posX: 100, posY: -50, health: 50, heading: 0 });
    expect(scavs[1]).toEqual({ id: 4, posX: 7, posY: 8, health: 25, heading: 200 });
  });

  it("decodes a ShotEvents frame", () => {
    // type=0x26, count=1, then [fromX=10, fromY=20, toX=30, toY=-40, kind=1] (LE).
    const buf = new Uint8Array([
      0x26, 1,
      10, 0, 0, 0, 20, 0, 0, 0, 30, 0, 0, 0, 0xd8, 0xff, 0xff, 0xff, 1,
    ]);
    const shots = decodeShotEvents(buf);
    expect(shots).toHaveLength(1);
    expect(shots[0]).toEqual({ fromX: 10, fromY: 20, toX: 30, toY: -40, shooterKind: 1 });
  });
});
