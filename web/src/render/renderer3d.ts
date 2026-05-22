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

  constructor(canvas: HTMLCanvasElement) {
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

    // Extraction zones (translucent green slabs on the floor). EXTRACTION_ZONES
    // entries are [minX, minY, maxX, maxY] tuples (whole units, see renderer.ts).
    const zoneMat = new THREE.MeshBasicMaterial({
      color: 0x4ad88a, transparent: true, opacity: 0.35,
    });
    for (const [minX, minY, maxX, maxY] of EXTRACTION_ZONES) {
      const w = maxX - minX;
      const d = maxY - minY;
      const slab = new THREE.Mesh(new THREE.BoxGeometry(w, 0.4, d), zoneMat);
      slab.position.set(minX + w / 2, 0.2, minY + d / 2);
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
