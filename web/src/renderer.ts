// Canvas2D top-down renderer: arena, walls, loot, and players.

import type { LootEntry } from "./protocol";

/** The arena is 100x100 whole world units (see protocol/SIMULATION.md). */
export const ARENA_UNITS = 100;

/** The map walls, in whole units [minX, minY, maxX, maxY] (SIM_VERSION 2). */
const WALLS: [number, number, number, number][] = [
  [20, 20, 25, 60],
  [75, 40, 80, 80],
  [35, 30, 65, 35],
  [40, 68, 60, 72],
];

/**
 * Extraction zones in whole units [minX, minY, maxX, maxY], from the server's
 * gamemap: north and south. Stand in one to extract.
 */
export const EXTRACTION_ZONES: [number, number, number, number][] = [
  [44, 2, 56, 8], // north
  [44, 92, 56, 98], // south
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

export interface ScavView {
  x: number;
  y: number;
  alive: boolean;
}

export interface Tracer {
  fromX: number;
  fromY: number;
  toX: number;
  toY: number;
  age: number; // frames since fired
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
  remotes: { x: number; y: number; alive: boolean }[];
  loot: LootEntry[];
  scavs: ScavView[];
  aim: { x: number; y: number } | null;
  tracers: Tracer[];
  // Actor-centric view + transient effect channels consumed by the 3D renderer.
  // (The 2D renderer ignores these and uses the fields above.)
  actors: ActorView[];
  shots: ShotView[];
  damageEvents: DamageEvent[];
  deathEvents: DeathEvent[];
}

const LOOT_COLORS: Record<number, string> = {
  1: "#d8b34a", // ammo
  2: "#4ad88a", // medkit
  3: "#d84a9c", // valuable
};

/** Draw one frame of the game onto the 2D context. */
export function render(ctx: CanvasRenderingContext2D, s: RenderState) {
  const { size } = s;
  ctx.fillStyle = "#14171c";
  ctx.fillRect(0, 0, size, size);

  // Extraction zones (drawn under everything else).
  for (const zone of EXTRACTION_ZONES) {
    const a = worldToScreen(zone[0], zone[1], size);
    const b = worldToScreen(zone[2], zone[3], size);
    ctx.fillStyle = "rgba(74,216,138,0.18)";
    ctx.fillRect(a.x, a.y, b.x - a.x, b.y - a.y);
    ctx.strokeStyle = "rgba(74,216,138,0.7)";
    ctx.lineWidth = 1;
    ctx.strokeRect(a.x, a.y, b.x - a.x, b.y - a.y);
    const c = zoneCenter(zone);
    const cp = worldToScreen(c.x, c.y, size);
    ctx.fillStyle = "rgba(74,216,138,0.9)";
    ctx.font = "10px ui-monospace, monospace";
    ctx.textAlign = "center";
    ctx.textBaseline = "middle";
    ctx.fillText("EXTRACT", cp.x, cp.y);
  }

  // Walls.
  ctx.fillStyle = "#3a4250";
  for (const [minX, minY, maxX, maxY] of WALLS) {
    const a = worldToScreen(minX, minY, size);
    const b = worldToScreen(maxX, maxY, size);
    ctx.fillRect(a.x, a.y, b.x - a.x, b.y - a.y);
  }

  // Loot.
  for (const item of s.loot) {
    const p = worldToScreen(item.posX / 65536, item.posY / 65536, size);
    ctx.fillStyle = LOOT_COLORS[item.itemType] ?? "#888";
    ctx.fillRect(p.x - 3, p.y - 3, 6, 6);
  }

  // Scavs (orange AI bots).
  for (const sc of s.scavs) {
    if (!sc.alive) continue;
    dot(ctx, worldToScreen(sc.x, sc.y, size), "#e08a2a");
  }

  // Remote players.
  for (const r of s.remotes) {
    if (!r.alive) continue;
    const p = worldToScreen(r.x, r.y, size);
    dot(ctx, p, "#e0584a");
  }

  // Local player.
  const localP = worldToScreen(s.localX, s.localY, size);

  // Aim line from the local player toward the mouse, plus a crosshair.
  if (s.aim) {
    const aimP = worldToScreen(s.aim.x, s.aim.y, size);
    ctx.strokeStyle = "rgba(216,221,230,0.25)";
    ctx.lineWidth = 1;
    ctx.beginPath();
    ctx.moveTo(localP.x, localP.y);
    ctx.lineTo(aimP.x, aimP.y);
    ctx.stroke();
    crosshair(ctx, aimP);
  }

  // Shot tracers (fade out as they age).
  for (const t of s.tracers) {
    const alpha = Math.max(0, 1 - t.age / TRACER_LIFETIME);
    if (alpha <= 0) continue;
    const a = worldToScreen(t.fromX, t.fromY, size);
    const b = worldToScreen(t.toX, t.toY, size);
    ctx.strokeStyle = `rgba(255,236,150,${alpha})`;
    ctx.lineWidth = 2;
    ctx.beginPath();
    ctx.moveTo(a.x, a.y);
    ctx.lineTo(b.x, b.y);
    ctx.stroke();
  }

  // Local player (drawn last so it sits on top).
  dot(ctx, localP, "#4a9ce0");
}

/** Frames over which a shot tracer fades to nothing. */
export const TRACER_LIFETIME = 12;

function crosshair(ctx: CanvasRenderingContext2D, p: ScreenPoint) {
  ctx.strokeStyle = "rgba(216,221,230,0.85)";
  ctx.lineWidth = 1;
  const r = 7;
  const gap = 2;
  ctx.beginPath();
  ctx.moveTo(p.x - r, p.y);
  ctx.lineTo(p.x - gap, p.y);
  ctx.moveTo(p.x + gap, p.y);
  ctx.lineTo(p.x + r, p.y);
  ctx.moveTo(p.x, p.y - r);
  ctx.lineTo(p.x, p.y - gap);
  ctx.moveTo(p.x, p.y + gap);
  ctx.lineTo(p.x, p.y + r);
  ctx.stroke();
}

function dot(ctx: CanvasRenderingContext2D, p: ScreenPoint, color: string) {
  ctx.fillStyle = color;
  ctx.beginPath();
  ctx.arc(p.x, p.y, 6, 0, Math.PI * 2);
  ctx.fill();
}
