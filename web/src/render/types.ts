import type { RenderState } from "../renderer";

/** A pluggable game renderer. Both the 2D and 3D renderers implement this so
 * the match loop is agnostic to the draw backend. */
export interface GameRenderer {
  /** (Re)size the drawing surface to a square of `size` CSS pixels. */
  resize(size: number): void;
  /** Draw one frame. */
  render(state: RenderState): void;
  /** Map a canvas-relative pixel to a world-ground coordinate (world units),
   * or null if the pixel maps to no ground (only possible in 3D). */
  screenToWorld(px: number, py: number): { x: number; y: number } | null;
  /** Release GPU/DOM resources. */
  dispose(): void;
}

export type RendererMode = "2d" | "3d";
