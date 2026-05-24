import { forwardRef, useEffect, useImperativeHandle, useRef } from "react";
import type { RenderState } from "../renderer";
import { Renderer3D } from "../render/renderer3d";
import type { GameRenderer } from "../render/types";

export interface GameViewHandle {
  /** Map a canvas-relative pixel to world ground coords (or null). */
  screenToWorld(px: number, py: number): { x: number; y: number } | null;
}

interface GameViewProps {
  state: RenderState;
}

/** GameView hosts the canvas and the 3D renderer, drives the render loop, and
 * exposes screen→world mapping so the match loop can aim correctly. */
export const GameView = forwardRef<GameViewHandle, GameViewProps>(
  function GameView({ state }, ref) {
    const canvasRef = useRef<HTMLCanvasElement>(null);
    const rendererRef = useRef<GameRenderer | null>(null);
    const stateRef = useRef(state);
    stateRef.current = state;

    useImperativeHandle(ref, () => ({
      screenToWorld: (px, py) => rendererRef.current?.screenToWorld(px, py) ?? null,
    }), []);

    useEffect(() => {
      const canvas = canvasRef.current;
      if (!canvas) return;
      const renderer: GameRenderer = new Renderer3D(canvas);
      rendererRef.current = renderer;

      // Size the drawing surface to however much room the canvas's box has,
      // and keep it in sync as the window/layout changes.
      const fit = () => renderer.resize(canvas.clientWidth, canvas.clientHeight);
      fit();
      const ro = new ResizeObserver(fit);
      ro.observe(canvas);

      let raf = 0;
      const loop = () => {
        renderer.render(stateRef.current);
        raf = requestAnimationFrame(loop);
      };
      raf = requestAnimationFrame(loop);

      return () => {
        cancelAnimationFrame(raf);
        ro.disconnect();
        renderer.dispose();
        rendererRef.current = null;
      };
    }, []);

    return <canvas ref={canvasRef} className="game-canvas" />;
  },
);
