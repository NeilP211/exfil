import { describe, expect, it } from "vitest";
import { Renderer2D } from "./renderer2d";

function fakeCanvas(): HTMLCanvasElement {
  // jsdom isn't enabled; a minimal stub is enough for screenToWorld math.
  return { getContext: () => ({}) } as unknown as HTMLCanvasElement;
}

describe("Renderer2D.screenToWorld", () => {
  it("maps pixels linearly to the 100-unit arena", () => {
    const r = new Renderer2D(fakeCanvas());
    r.resize(600);
    expect(r.screenToWorld(0, 0)).toEqual({ x: 0, y: 0 });
    expect(r.screenToWorld(600, 600)).toEqual({ x: 100, y: 100 });
    expect(r.screenToWorld(300, 300)).toEqual({ x: 50, y: 50 });
  });
});
