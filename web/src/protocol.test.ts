import { describe, expect, it } from "vitest";
import {
  encodeHello,
  encodeInput,
  encodeSnapshotAck,
  decodeWelcome,
  decodeDeltaSnapshot,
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
});
