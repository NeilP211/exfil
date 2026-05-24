// Shared render geometry, constants, and the actor-centric view types the 3D
// renderer consumes.

import type { LootEntry } from "./protocol";

/** The arena is 200x200 whole world units (see protocol/SIMULATION.md). */
export const ARENA_UNITS = 200;

/**
 * Extraction zones in whole units [minX, minY, maxX, maxY], from the server's
 * gamemap: north and south (beyond the doorways). Stand in one to extract.
 */
export const EXTRACTION_ZONES: [number, number, number, number][] = [
  [88, 4, 112, 16], // north
  [88, 184, 112, 196], // south
];

/**
 * Map walls [minX, minY, maxX, maxY] in world units. Mirrors the server sim
 * (SIMULATION.md, SIM_VERSION 4) and is the single source the 3D scene and the
 * tracer-clipping use.
 */
export const WALLS: [number, number, number, number][] = [
  [63, 0, 68, 23],
  [63, 41, 68, 91],
  [63, 109, 68, 159],
  [63, 177, 68, 200],
  [132, 0, 137, 23],
  [132, 41, 137, 91],
  [132, 109, 137, 159],
  [132, 177, 137, 200],
  [0, 63, 91, 68],
  [109, 63, 200, 68],
  [0, 132, 91, 137],
  [109, 132, 200, 137],
  [82, 82, 92, 92],
  [108, 108, 118, 118],
  [28, 28, 40, 40],
  [160, 28, 172, 40],
  [28, 160, 40, 172],
  [160, 160, 172, 172],
];

/** True if the world-unit point (x, y) lies inside any wall. */
export function pointInWall(x: number, y: number): boolean {
  for (const [minX, minY, maxX, maxY] of WALLS) {
    if (x >= minX && x <= maxX && y >= minY && y <= maxY) return true;
  }
  return false;
}

/**
 * Clip the segment from (fromX,fromY) toward (toX,toY) at the first wall it
 * enters, sampling at ~1-unit steps. Returns the point just before the wall so
 * a shot tracer stops at cover instead of drawing straight through it; returns
 * the original end point when the path is clear.
 */
export function clipRayToWalls(
  fromX: number,
  fromY: number,
  toX: number,
  toY: number,
): { x: number; y: number } {
  const dx = toX - fromX;
  const dy = toY - fromY;
  const steps = Math.max(1, Math.ceil(Math.hypot(dx, dy)));
  for (let i = 1; i <= steps; i++) {
    const t = i / steps;
    if (pointInWall(fromX + dx * t, fromY + dy * t)) {
      const tb = (i - 1) / steps;
      return { x: fromX + dx * tb, y: fromY + dy * tb };
    }
  }
  return { x: toX, y: toY };
}

export interface ScreenPoint {
  x: number;
  y: number;
}

/** Map a world-unit coordinate onto a square canvas of `size` pixels. */
export function worldToScreen(wx: number, wy: number, size: number): ScreenPoint {
  const scale = size / ARENA_UNITS;
  return { x: wx * scale, y: wy * scale };
}

/** The world-unit centre of a zone given as [minX, minY, maxX, maxY]. */
export function zoneCenter(
  zone: [number, number, number, number],
): { x: number; y: number } {
  return { x: (zone[0] + zone[2]) / 2, y: (zone[1] + zone[3]) / 2 };
}

/** True if (wx, wy) world-unit point lies inside the given zone. */
export function pointInZone(
  wx: number,
  wy: number,
  zone: [number, number, number, number],
): boolean {
  return wx >= zone[0] && wx <= zone[2] && wy >= zone[1] && wy <= zone[3];
}

/** Max health used to scale health bars. */
export const PLAYER_MAX_HEALTH = 100;
export const SCAV_MAX_HEALTH = 50; // mirrors server scav.ScavMaxHealth

export type ActorKind = "local" | "enemy" | "scav";

/** One actor (player or scav) for the 3D renderer, with facing + health. */
export interface ActorView {
  id: string; // stable key: "local", "enemy:<slot>", "scav:<id>"
  kind: ActorKind;
  x: number;
  y: number;
  heading: number; // radians; facing direction
  health: number;
  maxHealth: number;
  alive: boolean;
}

/** A shot fired this frame, in world units, tagged by who fired it. */
export interface ShotView {
  fromX: number;
  fromY: number;
  toX: number;
  toY: number;
  kind: "player" | "scav";
}

/** A damage application detected this frame (for hit flash + damage numbers). */
export interface DamageEvent {
  id: string;
  x: number;
  y: number;
  amount: number;
  targetKind: ActorKind;
}

/** An actor death detected this frame (for dissolve + particles + kill feed). */
export interface DeathEvent {
  id: string;
  kind: ActorKind;
  x: number;
  y: number;
}

export interface RenderState {
  size: number;
  localX: number;
  localY: number;
  loot: LootEntry[];
  aim: { x: number; y: number } | null;
  actors: ActorView[];
  shots: ShotView[];
  damageEvents: DamageEvent[];
  deathEvents: DeathEvent[];
}
