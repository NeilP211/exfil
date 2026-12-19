import { describe, expect, it } from "vitest";
import { nearestLoot, pixelToWorld, renderTickFor } from "./gameHelpers";
import { FIXED_ONE } from "./connection";
import { ARENA_UNITS } from "./renderer";
import type { LootEntry } from "./protocol";

const wu = (v: number) => Math.round(v * FIXED_ONE); // world units → Q16.16

describe("pixelToWorld", () => {
  it("maps canvas origin to world origin", () => {
    expect(pixelToWorld(0, 600)).toBe(0);
  });

  it("maps canvas far edge to ARENA_UNITS", () => {
    expect(pixelToWorld(600, 600)).toBe(ARENA_UNITS);
  });

  it("maps canvas centre to arena centre", () => {
    expect(pixelToWorld(300, 600)).toBe(ARENA_UNITS / 2);
  });
});

describe("nearestLoot", () => {
  const makeItem = (id: number, x: number, y: number): LootEntry => ({
    id,
    itemType: 1,
    posX: wu(x),
    posY: wu(y),
  });

  it("returns null when list is empty", () => {
    expect(nearestLoot([], 50, 50, 3)).toBeNull();
  });

  it("returns null when all items are beyond maxDist", () => {
    const items = [makeItem(1, 60, 60)];
    expect(nearestLoot(items, 50, 50, 3)).toBeNull();
  });

  it("returns the item when it is exactly at maxDist", () => {
    const items = [makeItem(1, 53, 50)];
    const result = nearestLoot(items, 50, 50, 3);
    expect(result).not.toBeNull();
    expect(result!.id).toBe(1);
  });

  it("returns the nearest item within maxDist", () => {
    const items = [makeItem(1, 51, 50), makeItem(2, 52, 50)];
    const result = nearestLoot(items, 50, 50, 3);
    expect(result!.id).toBe(1);
  });

  it("ignores items just outside maxDist while returning the close one", () => {
    const items = [makeItem(1, 60, 60), makeItem(2, 51, 50)];
    const result = nearestLoot(items, 50, 50, 3);
    expect(result!.id).toBe(2);
  });
});

describe("renderTickFor", () => {
  it("renders remote players interpTicks behind the newest snapshot", () => {
    expect(renderTickFor(100, 6)).toBe(94);
  });

  it("never goes below tick 0 right after the server starts", () => {
    expect(renderTickFor(3, 6)).toBe(0);
  });
});
