# Exfil — Tilted Isometric 3D Renderer

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development. Steps use checkbox (`- [ ]`) syntax.

**Goal:** Render the existing planar game in tilted-isometric 3D with Three.js, keeping the Canvas2D renderer as a runtime toggle. Purely a frontend draw-layer change — the Rust sim, Go server, binary protocol, prediction/reconciliation/lag-comp, and every Go/Rust test are untouched.

**Architecture:** A `GameRenderer` interface abstracts drawing and screen→world mapping. `Renderer2D` wraps the current Canvas2D `render()`; `Renderer3D` is a Three.js scene with a tilted follow camera. `GameView` hosts a `<canvas>`, owns the active renderer, runs the rAF loop, and exposes `screenToWorld(px,py)` via an imperative handle so `Match`'s aim/shoot handler stays correct in both modes (in 3D, screen→world is a raycast onto the ground plane). The same `RenderState` (world-unit positions already flowing from the server) feeds both renderers.

**Tech Stack:** TypeScript, React, **Three.js** (new dep), existing Vite/Vitest.

**Scope:** Frontend only (`web/`). No server/protocol/sim changes — the netcode resume substance is deliberately not touched. The full Go/Rust/CI suite stays green by construction.

**Conventions:** Commit directly to `main`, descriptive messages, no `Co-Authored-By`, never `--no-verify`; GPG-signing failure → `git -c commit.gpgsign=false commit ...`. After each task `cd web && npm run build && npm test`; at the end also sanity-check `cd server && go test ./...` and `cargo test --workspace` are still green (untouched). Then `git push origin main`.

**Coordinate convention:** world (x, y) maps to Three.js (x, **z**); up is +y. The arena spans world 0..100 in both axes (`ARENA_UNITS = 100`).

---

## Task 1: Renderer abstraction + GameView refactor (2D still default)

Introduce the abstraction and route aim through it, with the 2D renderer unchanged behind it, so nothing visibly changes yet and shooting keeps working.

**Files:**
- Create: `web/src/render/types.ts`
- Create: `web/src/render/renderer2d.ts`
- Modify: `web/src/components/GameView.tsx`
- Modify: `web/src/Match.tsx`
- Create: `web/src/render/renderer2d.test.ts`

- [ ] **Step 1: Define the renderer interface**

`web/src/render/types.ts`:
```typescript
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
```

- [ ] **Step 2: Write the failing test for the 2D screen→world**

`web/src/render/renderer2d.test.ts`:
```typescript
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
```

- [ ] **Step 3: Run it to confirm failure**

Run: `cd web && npm test`
Expected: FAIL — `renderer2d.ts` does not exist.

- [ ] **Step 4: Implement Renderer2D (wraps the existing draw)**

`web/src/render/renderer2d.ts`:
```typescript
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
```

- [ ] **Step 5: Refactor GameView to host a renderer and expose screenToWorld**

Replace `web/src/components/GameView.tsx` with a `forwardRef` component that
owns the active renderer, runs the rAF loop, and exposes an imperative handle:
```typescript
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

    return <canvas ref={canvasRef} className="game-canvas" />;
  },
);
```
(Note: this imports `Renderer3D`, created in Task 2. To keep Task 1
self-contained and building, temporarily create a stub `web/src/render/renderer3d.ts`
that re-exports `Renderer2D as Renderer3D`; Task 2 replaces it with the real
implementation.)

`web/src/render/renderer3d.ts` (temporary stub for Task 1):
```typescript
export { Renderer2D as Renderer3D } from "./renderer2d";
```

- [ ] **Step 6: Update Match to use the renderer's screenToWorld and add the mode**

In `web/src/Match.tsx`:
- Import `GameViewHandle` and `RendererMode`; add `const gameViewRef = useRef<GameViewHandle>(null);` and `const [renderMode, setRenderMode] = useState<RendererMode>("2d");` (Task 4 flips the default to "3d").
- Pass `ref={gameViewRef}` and `mode={renderMode}` to `<GameView>`.
- In the mouse-down (shoot) handler, replace the `pixelToWorld(...)` aim computation with the renderer's mapping:
```typescript
      const world = gameViewRef.current?.screenToWorld(e.clientX - rect.left, e.clientY - rect.top);
      if (!world) return;
      const aimX = Math.round((world.x - localX) * FIXED_ONE);
      const aimY = Math.round((world.y - localY) * FIXED_ONE);
```
- In the rAF state-builder, compute `aim` from the mouse pixel via the renderer too:
```typescript
      const aimWorld = gameViewRef.current?.screenToWorld(mousePxRef.current.x, mousePxRef.current.y);
      const aim = aimWorld ?? null;
```
  (Remove the old `pixelToWorld`-based `aim`; keep `pixelToWorld` imported only if still used elsewhere — if not, drop the import.)
- Add a `keydown` branch for `KeyV` that toggles `setRenderMode((m) => (m === "2d" ? "3d" : "2d"))`.

- [ ] **Step 7: Verify and commit**

Run: `cd web && npm run build && npm test`
Expected: build clean, all tests pass (including the new Renderer2D test). The
game still renders in 2D and shooting still works (now via the abstraction).
```bash
git add web/src/render/ web/src/components/GameView.tsx web/src/Match.tsx
git commit -m "Add GameRenderer abstraction; route aim through it (2D unchanged)"
```

## Task 2: Three.js scene — camera, ground, walls, zones, raycast

**Files:**
- Modify: `web/package.json` (add `three`, `@types/three`)
- Replace: `web/src/render/renderer3d.ts` (real implementation)

- [ ] **Step 1: Add Three.js**

Run: `cd web && npm install three@^0.169.0 && npm install -D @types/three@^0.169.0`

- [ ] **Step 2: Implement the static 3D scene + screen→world**

Replace `web/src/render/renderer3d.ts` with a Three.js renderer. This task
builds the static scene (camera, lights, ground, extruded walls, extraction
zones) and the ground raycast; Task 3 adds the dynamic entities.
```typescript
import * as THREE from "three";
import { ARENA_UNITS, EXTRACTION_ZONES, type RenderState } from "../renderer";
import type { GameRenderer } from "./types";

// The map walls, [minX, minY, maxX, maxY] in world units (mirrors SIMULATION.md / renderer.ts).
const WALLS: [number, number, number, number][] = [
  [20, 20, 25, 60],
  [75, 40, 80, 80],
  [35, 30, 65, 35],
  [40, 68, 60, 72],
];

const WALL_HEIGHT = 6;

/** Renderer3D draws the planar game in tilted-isometric 3D with Three.js. */
export class Renderer3D implements GameRenderer {
  private renderer: THREE.WebGLRenderer;
  private scene = new THREE.Scene();
  private camera: THREE.PerspectiveCamera;
  private raycaster = new THREE.Raycaster();
  private ground = new THREE.Plane(new THREE.Vector3(0, 1, 0), 0);
  private size = 600;

  // Entity mesh pools (filled in Task 3).
  // ...placeholders so the field types exist:
  // (Task 3 adds player/remote/scav/loot/tracer/aim handling.)

  constructor(private canvas: HTMLCanvasElement) {
    this.renderer = new THREE.WebGLRenderer({ canvas, antialias: true });
    this.renderer.setClearColor(0x0c0e12);

    this.camera = new THREE.PerspectiveCamera(50, 1, 0.1, 500);

    this.scene.add(new THREE.AmbientLight(0xffffff, 0.6));
    const dir = new THREE.DirectionalLight(0xffffff, 0.9);
    dir.position.set(40, 80, 20);
    this.scene.add(dir);

    // Ground (world 0..100 in x and z; centred at 50,0,50).
    const ground = new THREE.Mesh(
      new THREE.PlaneGeometry(ARENA_UNITS, ARENA_UNITS),
      new THREE.MeshStandardMaterial({ color: 0x14171c }),
    );
    ground.rotation.x = -Math.PI / 2;
    ground.position.set(ARENA_UNITS / 2, 0, ARENA_UNITS / 2);
    this.scene.add(ground);

    // Walls (extruded boxes).
    const wallMat = new THREE.MeshStandardMaterial({ color: 0x3a4250 });
    for (const [minX, minY, maxX, maxY] of WALLS) {
      const w = maxX - minX;
      const d = maxY - minY;
      const box = new THREE.Mesh(new THREE.BoxGeometry(w, WALL_HEIGHT, d), wallMat);
      box.position.set(minX + w / 2, WALL_HEIGHT / 2, minY + d / 2);
      this.scene.add(box);
    }

    // Extraction zones (translucent green slabs on the floor).
    const zoneMat = new THREE.MeshBasicMaterial({
      color: 0x4ad88a, transparent: true, opacity: 0.35,
    });
    for (const z of EXTRACTION_ZONES) {
      const w = z.maxX - z.minX;
      const d = z.maxY - z.minY;
      const slab = new THREE.Mesh(new THREE.BoxGeometry(w, 0.4, d), zoneMat);
      slab.position.set(z.minX + w / 2, 0.2, z.minY + d / 2);
      this.scene.add(slab);
    }
  }

  resize(size: number): void {
    this.size = size;
    this.renderer.setSize(size, size, false);
    this.camera.aspect = 1;
    this.camera.updateProjectionMatrix();
  }

  render(state: RenderState): void {
    // Tilted follow camera: high, behind (+z), looking at the player.
    const px = state.localX;
    const pz = state.localY;
    this.camera.position.set(px, 70, pz + 55);
    this.camera.lookAt(px, 0, pz);

    // Task 3 updates entity meshes from `state` here.
    this.updateEntities(state);

    this.renderer.render(this.scene, this.camera);
  }

  screenToWorld(pxPixel: number, pyPixel: number): { x: number; y: number } | null {
    const ndc = new THREE.Vector2(
      (pxPixel / this.size) * 2 - 1,
      -((pyPixel / this.size) * 2 - 1),
    );
    this.raycaster.setFromCamera(ndc, this.camera);
    const hit = new THREE.Vector3();
    if (this.raycaster.ray.intersectPlane(this.ground, hit)) {
      return { x: hit.x, y: hit.z };
    }
    return null;
  }

  // Placeholder; Task 3 implements entity rendering.
  protected updateEntities(_state: RenderState): void {}

  dispose(): void {
    this.renderer.dispose();
    this.scene.traverse((obj) => {
      if (obj instanceof THREE.Mesh) {
        obj.geometry.dispose();
        const m = obj.material;
        if (Array.isArray(m)) m.forEach((x) => x.dispose());
        else m.dispose();
      }
    });
  }
}
```
Note: `EXTRACTION_ZONES` entries are `{ minX, minY, maxX, maxY }` (raw whole
units, matching `renderer.ts`). If the existing type differs, adapt the field
access accordingly.

- [ ] **Step 3: Verify build**

Run: `cd web && npm run build && npm test`
Expected: build clean, tests pass. (Switching to 3D via the `V` key now shows
the static arena in 3D following the player; entities arrive in Task 3.)

- [ ] **Step 4: Commit**

```bash
git add web/package.json web/package-lock.json web/src/render/renderer3d.ts
git commit -m "Add Three.js 3D renderer: tilted follow camera, arena, walls, zones"
```

## Task 3: 3D dynamic entities — players, scavs, loot, tracers, aim

**Files:**
- Modify: `web/src/render/renderer3d.ts`

- [ ] **Step 1: Implement entity rendering with mesh pools**

Replace the placeholder `updateEntities` and add pooled meshes. Use simple
pools (allocate on demand, hide unused) so nothing is created/destroyed per
frame:
- **Local player:** one blue cylinder (radius ~1.2, height ~3) at `(localX, 1.5, localY)`.
- **Remotes:** a pool of red cylinders; position the live ones, hide the rest.
- **Scavs:** a pool of orange cylinders at each scav `(x, 1.5, y)` (positions are already world units in `RenderState.scavs`).
- **Loot:** a pool of small boxes (~1.2³) at `(x, 0.6, y)`, coloured by `loot.itemType` (1 ammo gold `0xd8b34a`, 2 medkit green `0x4ad88a`, 3 valuable pink `0xd84a9c`); loot positions in `RenderState.loot` are raw Q16.16 — divide by 65536.
- **Tracers:** for each `RenderState.tracers` entry draw a `THREE.Line` from `(fromX, 1.5, fromY)` to `(toX, 1.5, toY)`; fade opacity by `age / TRACER_LIFETIME`. Rebuild the tracer lines each frame from a small pool.
- **Aim marker:** a thin ring/torus laid flat on the ground at `state.aim` (if non-null) to show where you're aiming.

Add the pools as fields in the constructor (e.g. `this.scavPool: THREE.Mesh[] = []`, a helper `acquire(pool, factory)` that grows the pool as needed and a per-frame index reset that hides leftovers). Keep it readable.

- [ ] **Step 2: Verify build and the 2D path still works**

Run: `cd web && npm run build && npm test`
Expected: clean. Toggling `V` switches between the working 2D view and the 3D
view with all entities.

- [ ] **Step 3: Commit**

```bash
git add web/src/render/renderer3d.ts
git commit -m "Render players, scavs, loot, tracers, and aim marker in 3D"
```

## Task 4: Default to 3D, finish, verify

**Files:**
- Modify: `web/src/Match.tsx`, `web/src/components/Hud.tsx`

- [ ] **Step 1: Default to 3D and advertise the toggle**

In `Match.tsx` change the initial render mode to `"3d"`:
`const [renderMode, setRenderMode] = useState<RendererMode>("3d");`
In `Hud.tsx`, add `· V toggles 2D/3D` to the controls line so the toggle is discoverable.

- [ ] **Step 2: Full verification**

Run all and confirm green:
- `cd web && npm run build && npm test`
- `cd server && go test ./...` (untouched — must still pass)
- `cargo test --workspace` and `cargo clippy --workspace -- -D warnings` (untouched)

- [ ] **Step 3: Commit and push**

```bash
git add web/src/Match.tsx web/src/components/Hud.tsx
git commit -m "Default to the 3D renderer; document the V toggle"
git push origin main
```

## Milestone check

- The game renders in tilted-isometric 3D by default: a lit arena floor,
  extruded walls, green extraction slabs, a blue player capsule, orange scavs,
  red remote players, coloured loot crates, shot tracers, and a ground aim
  marker — the camera following the player.
- `V` toggles back to the original Canvas2D view (kept as a fallback).
- Mouse aim/shoot works in both modes (3D via a ground raycast).
- The Go/Rust suites and CI are still green — no server, protocol, or sim
  files were touched.

## Self-review notes

- Pure frontend: only `web/` changes. The deterministic sim, Go server, binary
  protocol, prediction/reconciliation/lag-comp, and all their tests are
  untouched — the netcode resume substance is unaffected by design.
- The one correctness risk is aim in 3D: solved by routing `Match`'s
  aim/shoot through `GameView.screenToWorld`, which raycasts the cursor onto
  the ground plane in 3D (and is the trivial linear map in 2D). The 2D map is
  unit-tested; the 3D raycast is build- and browser-verified.
- The 2D renderer is preserved behind the same interface and reachable with
  `V`, so nothing is lost.
