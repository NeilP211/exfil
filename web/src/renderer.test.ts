import { describe, expect, it } from "vitest";
import { worldToScreen, ARENA_UNITS } from "./renderer";

describe("renderer geometry", () => {
  it("maps the arena origin to the canvas origin", () => {
    expect(worldToScreen(0, 0, 800)).toEqual({ x: 0, y: 0 });
  });

  it("maps the arena far corner to the canvas far corner", () => {
    expect(worldToScreen(ARENA_UNITS, ARENA_UNITS, 800)).toEqual({ x: 800, y: 800 });
  });

  it("maps the arena centre to the canvas centre", () => {
    expect(worldToScreen(ARENA_UNITS / 2, ARENA_UNITS / 2, 800)).toEqual({
      x: 400,
      y: 400,
    });
  });
});
