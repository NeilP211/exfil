import * as THREE from "three";
import { EffectComposer } from "three/examples/jsm/postprocessing/EffectComposer.js";
import { RenderPass } from "three/examples/jsm/postprocessing/RenderPass.js";
import { UnrealBloomPass } from "three/examples/jsm/postprocessing/UnrealBloomPass.js";
import { ShaderPass } from "three/examples/jsm/postprocessing/ShaderPass.js";
import { OutputPass } from "three/examples/jsm/postprocessing/OutputPass.js";
import { FXAAShader } from "three/examples/jsm/shaders/FXAAShader.js";

// Combined vignette + subtle chromatic-aberration grade. Runs after bloom so the
// glow gets the cinematic edge darkening and a faint RGB split toward the edges.
const NeonGradeShader = {
  uniforms: {
    tDiffuse: { value: null as THREE.Texture | null },
    vignette: { value: 1.15 },
    aberration: { value: 0.0016 },
  },
  vertexShader: /* glsl */ `
    varying vec2 vUv;
    void main() {
      vUv = uv;
      gl_Position = projectionMatrix * modelViewMatrix * vec4(position, 1.0);
    }`,
  fragmentShader: /* glsl */ `
    uniform sampler2D tDiffuse;
    uniform float vignette;
    uniform float aberration;
    varying vec2 vUv;
    void main() {
      vec2 d = vUv - 0.5;
      float r = texture2D(tDiffuse, vUv - d * aberration).r;
      float g = texture2D(tDiffuse, vUv).g;
      float b = texture2D(tDiffuse, vUv + d * aberration).b;
      vec3 col = vec3(r, g, b);
      float v = smoothstep(0.95, 0.25, length(d) * vignette);
      col *= mix(0.4, 1.0, v);
      gl_FragColor = vec4(col, 1.0);
    }`,
};

/**
 * PostFX wraps the post-processing stack: scene → bloom → neon grade
 * (vignette + chromatic aberration) → FXAA → output. Replaces a plain
 * renderer.render() call.
 */
export class PostFX {
  private composer: EffectComposer;
  private fxaa: ShaderPass;
  private pixelRatio: number;

  constructor(
    renderer: THREE.WebGLRenderer,
    scene: THREE.Scene,
    camera: THREE.Camera,
    width: number,
    height: number,
  ) {
    this.pixelRatio = renderer.getPixelRatio();
    this.composer = new EffectComposer(renderer);
    this.composer.addPass(new RenderPass(scene, camera));

    const bloom = new UnrealBloomPass(new THREE.Vector2(width, height), 0.85, 0.4, 0.6);
    this.composer.addPass(bloom);

    this.composer.addPass(new ShaderPass(NeonGradeShader));

    this.fxaa = new ShaderPass(FXAAShader);
    this.composer.addPass(this.fxaa);

    this.composer.addPass(new OutputPass());
    this.resize(width, height);
  }

  resize(width: number, height: number): void {
    this.composer.setSize(width, height);
    this.fxaa.material.uniforms["resolution"].value.set(
      1 / (width * this.pixelRatio),
      1 / (height * this.pixelRatio),
    );
  }

  render(): void {
    this.composer.render();
  }

  dispose(): void {
    this.composer.dispose();
  }
}
