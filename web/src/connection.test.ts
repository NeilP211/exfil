import { describe, expect, it } from "vitest";
import { worldUnits, FIXED_ONE } from "./connection";
import { encodeInput, TYPE_INPUT } from "./protocol";

describe("connection helpers", () => {
  it("converts Q16.16 fixed-point to world units", () => {
    expect(worldUnits(FIXED_ONE)).toBe(1);
    expect(worldUnits(FIXED_ONE * 50)).toBe(50);
    expect(worldUnits(FIXED_ONE / 2)).toBeCloseTo(0.5);
  });
});

describe("sendInputWithSeq encoding", () => {
  // sendInputWithSeq uses encodeInput under the hood; verify the frame
  // layout so that the seq the WASM predict() returns is preserved.
  it("encodeInput carries the explicit seq in LE bytes 1-4", () => {
    const seq = 0xdeadbeef;
    const frame = encodeInput(seq, 1, -1);
    expect(frame[0]).toBe(TYPE_INPUT);
    const dv = new DataView(frame.buffer);
    expect(dv.getUint32(1, true)).toBe(seq);
    expect(dv.getInt8(5)).toBe(1);
    expect(dv.getInt8(6)).toBe(-1);
  });

  it("different seqs produce different frames", () => {
    const a = encodeInput(1, 0, 0);
    const b = encodeInput(2, 0, 0);
    // bytes 1-4 (seq) must differ
    expect(a[1]).not.toBe(b[1]);
  });
});
