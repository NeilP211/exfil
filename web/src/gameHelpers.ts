// Pure game-logic helpers used by Match — extracted for testability.

import type { LootEntry } from "./protocol";
import { FIXED_ONE } from "./connection";
import { ARENA_UNITS } from "./renderer";

/**
 * Convert a canvas-pixel X or Y coordinate to world units.
 * The canvas is a square of `canvasSize` pixels representing the arena.
 */
export function pixelToWorld(px: number, canvasSize: number): number {
  return (px / canvasSize) * ARENA_UNITS;
}

/**
 * The tick remote players are rendered at: `interpTicks` behind the newest
 * snapshot (clamped at 0). A shot must report this as its view tick, since the
 * server rewinds to the view tick to see what the shooter saw.
 */
export function renderTickFor(latestTick: number, interpTicks: number): number {
  return Math.max(0, latestTick - interpTicks);
}

/**
 * Return the loot item nearest to (localX, localY) that is within
 * `maxDist` world units, or null if none qualifies.
 * LootEntry.posX / posY are raw Q16.16 fixed-point.
 */
export function nearestLoot(
  items: LootEntry[],
  localX: number,
  localY: number,
  maxDist: number,
): LootEntry | null {
  let best: LootEntry | null = null;
  let bestDist2 = maxDist * maxDist;
  for (const item of items) {
    const wx = item.posX / FIXED_ONE;
    const wy = item.posY / FIXED_ONE;
    const dx = wx - localX;
    const dy = wy - localY;
    const d2 = dx * dx + dy * dy;
    if (d2 <= bestDist2) {
      bestDist2 = d2;
      best = item;
    }
  }
  return best;
}
