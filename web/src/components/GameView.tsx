import { useEffect, useRef } from "react";
import { render, type RenderState } from "../renderer";

/** GameView owns the canvas and paints whatever RenderState the match loop
 * hands it each animation frame. */
export function GameView({ state }: { state: RenderState }) {
  const canvasRef = useRef<HTMLCanvasElement>(null);
  const stateRef = useRef(state);
  stateRef.current = state;

  useEffect(() => {
    let raf = 0;
    const draw = () => {
      const ctx = canvasRef.current?.getContext("2d");
      if (ctx) render(ctx, stateRef.current);
      raf = requestAnimationFrame(draw);
    };
    raf = requestAnimationFrame(draw);
    return () => cancelAnimationFrame(raf);
  }, []);

  return <canvas ref={canvasRef} width={state.size} height={state.size} className="game-canvas" />;
}
