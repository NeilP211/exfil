import { describe, expect, it } from "vitest";
import { worldUnits, FIXED_ONE } from "./connection";

describe("connection helpers", () => {
  it("converts Q16.16 fixed-point to world units", () => {
    expect(worldUnits(FIXED_ONE)).toBe(1);
    expect(worldUnits(FIXED_ONE * 50)).toBe(50);
    expect(worldUnits(FIXED_ONE / 2)).toBeCloseTo(0.5);
  });
});
