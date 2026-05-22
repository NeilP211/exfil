import { render as draw2d, ARENA_UNITS, type RenderState } from "../renderer";
import type { GameRenderer } from "./types";

/** Renderer2D adapts the existing Canvas2D `render()` to the GameRenderer
 * interface. screen→world is the trivial linear pixel map. */
export class Renderer2D implements GameRenderer {
  private ctx: CanvasRenderingContext2D | null;
  private size = 600;

  constructor(private canvas: HTMLCanvasElement) {
    this.ctx = canvas.getContext("2d");
  }

  resize(size: number): void {
    this.size = size;
    this.canvas.width = size;
    this.canvas.height = size;
  }

  render(state: RenderState): void {
    if (this.ctx) draw2d(this.ctx, state);
  }

  screenToWorld(px: number, py: number): { x: number; y: number } {
    return { x: (px / this.size) * ARENA_UNITS, y: (py / this.size) * ARENA_UNITS };
  }

  dispose(): void {
    /* nothing to release for Canvas2D */
  }
}
