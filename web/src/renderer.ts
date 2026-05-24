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
