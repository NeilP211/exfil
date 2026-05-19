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

export interface ScreenPoint {
  x: number;
  y: number;
}

/** Map a world-unit coordinate onto a square canvas of `size` pixels. */
export function worldToScreen(wx: number, wy: number, size: number): ScreenPoint {
  const scale = size / ARENA_UNITS;
  return { x: wx * scale, y: wy * scale };
}

export interface RenderState {
  size: number;
  localX: number;
  localY: number;
  remotes: { x: number; y: number; alive: boolean }[];
  loot: LootEntry[];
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

  // Remote players.
  for (const r of s.remotes) {
    if (!r.alive) continue;
    const p = worldToScreen(r.x, r.y, size);
    dot(ctx, p, "#e0584a");
  }

  // Local player.
  dot(ctx, worldToScreen(s.localX, s.localY, size), "#4a9ce0");
}

function dot(ctx: CanvasRenderingContext2D, p: ScreenPoint, color: string) {
  ctx.fillStyle = color;
  ctx.beginPath();
  ctx.arc(p.x, p.y, 6, 0, Math.PI * 2);
  ctx.fill();
}
