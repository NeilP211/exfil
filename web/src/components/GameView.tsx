import { forwardRef, useEffect, useImperativeHandle, useRef } from "react";
import type { RenderState } from "../renderer";
import { Renderer2D } from "../render/renderer2d";
import { Renderer3D } from "../render/renderer3d";
import type { GameRenderer, RendererMode } from "../render/types";

export interface GameViewHandle {
  /** Map a canvas-relative pixel to world ground coords (or null). */
  screenToWorld(px: number, py: number): { x: number; y: number } | null;
}

interface GameViewProps {
  state: RenderState;
  mode: RendererMode;
}

/** GameView hosts the canvas and the active renderer, drives the render loop,
 * and exposes screen→world mapping so the match loop can aim correctly in
 * either mode. */
export const GameView = forwardRef<GameViewHandle, GameViewProps>(
  function GameView({ state, mode }, ref) {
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
      const renderer: GameRenderer =
        mode === "3d" ? new Renderer3D(canvas) : new Renderer2D(canvas);
      renderer.resize(stateRef.current.size);
      rendererRef.current = renderer;

      let raf = 0;
      const loop = () => {
        renderer.render(stateRef.current);
        raf = requestAnimationFrame(loop);
      };
      raf = requestAnimationFrame(loop);

      return () => {
        cancelAnimationFrame(raf);
        renderer.dispose();
        rendererRef.current = null;
      };
    }, [mode]);

    // key={mode} remounts the canvas on a renderer switch, so each renderer
    // gets a fresh element — a canvas that has held a WebGL context cannot
    // later return a 2D context (and vice-versa).
    return <canvas key={mode} ref={canvasRef} className="game-canvas" />;
  },
);
