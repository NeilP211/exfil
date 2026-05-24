import { describe, expect, it } from "vitest";
import {
  worldToScreen,
  zoneCenter,
  pointInZone,
  clipRayToWalls,
  ARENA_UNITS,
  EXTRACTION_ZONES,
} from "./renderer";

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

describe("extraction zones", () => {
  it("computes a zone centre", () => {
    expect(zoneCenter([44, 2, 56, 8])).toEqual({ x: 50, y: 5 });
  });

  it("detects a point inside a zone", () => {
    const c = zoneCenter(EXTRACTION_ZONES[0]);
    expect(pointInZone(c.x, c.y, EXTRACTION_ZONES[0])).toBe(true);
  });

  it("detects a point outside a zone", () => {
    expect(pointInZone(50, 50, EXTRACTION_ZONES[0])).toBe(false);
    expect(pointInZone(0, 0, EXTRACTION_ZONES[1])).toBe(false);
  });
});

describe("clipRayToWalls", () => {
  it("clips a shot tracer at the first wall (no shooting through walls)", () => {
    // The x[63,68] grid wall (solid for y in [41,91]) is between these points.
    const end = clipRayToWalls(50, 70, 90, 70);
    expect(end.x).toBeGreaterThan(50);
    expect(end.x).toBeLessThan(63); // stops before entering the wall
  });

  it("returns the full endpoint when the path is clear", () => {
    // Open ground in the north-west corner — no walls along this segment.
    expect(clipRayToWalls(10, 10, 40, 10)).toEqual({ x: 40, y: 10 });
  });
});
