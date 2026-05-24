// Procedural sound for Exfil — everything is synthesized with the Web Audio API
// (oscillators + noise + envelopes), so there are no audio assets to ship and
// the SFX match the synthy neon aesthetic. A single AudioContext is created
// lazily on the first user gesture (browser autoplay policy) and everything
// runs through a master gain that the mute toggle controls.

interface ToneOpts {
  type: OscillatorType;
  freq: number;
  freqEnd?: number;
  dur: number;
  gain: number;
  attack?: number;
  detune?: number;
}

export class AudioEngine {
  private ctx: AudioContext | null = null;
  private master: GainNode | null = null;
  private noiseBuf: AudioBuffer | null = null;
  private muted = false;
  private ambienceStop: (() => void) | null = null;

  /** Create/resume the context. Must be called from a user gesture the first
   * time, or the browser leaves it suspended. */
  resume(): void {
    if (!this.ctx) {
      this.ctx = new AudioContext();
      this.master = this.ctx.createGain();
      this.master.gain.value = this.muted ? 0 : 0.5;
      this.master.connect(this.ctx.destination);
      this.noiseBuf = this.makeNoise(this.ctx, 0.5);
    }
    if (this.ctx.state === "suspended") void this.ctx.resume();
  }

  setMuted(m: boolean): void {
    this.muted = m;
    if (this.master) this.master.gain.value = m ? 0 : 0.5;
  }

  isMuted(): boolean {
    return this.muted;
  }

  dispose(): void {
    this.stopAmbience();
    if (this.ctx) void this.ctx.close();
    this.ctx = null;
    this.master = null;
  }

  // ---- one-shot SFX -------------------------------------------------------

  /** Per-weapon fire sound (ids match the loadout: 0 pistol … 3 shotgun). */
  gun(weapon: number): void {
    switch (weapon) {
      case 1: // auto rifle — snappy, lower
        this.tone({ type: "square", freq: 300, freqEnd: 150, dur: 0.07, gain: 0.22 });
        break;
      case 2: // sniper — boom
        this.tone({ type: "sine", freq: 130, freqEnd: 48, dur: 0.34, gain: 0.5 });
        this.noise(0.18, 0.35, "lowpass", 1400);
        break;
      case 3: // shotgun — broadband chunk
        this.noise(0.22, 0.45, "lowpass", 2200);
        this.tone({ type: "square", freq: 120, freqEnd: 60, dur: 0.16, gain: 0.25 });
        break;
      default: // pistol — punchy pew
        this.tone({ type: "square", freq: 440, freqEnd: 170, dur: 0.11, gain: 0.32 });
    }
  }

  /** An enemy scav firing — harsher and distinct from the player's guns. */
  scavShot(): void {
    this.tone({ type: "sawtooth", freq: 240, freqEnd: 120, dur: 0.1, gain: 0.18, detune: 12 });
  }

  /** A scav noticing the player — a quick rising two-note alert. */
  scavAlert(): void {
    this.tone({ type: "triangle", freq: 620, dur: 0.08, gain: 0.22 });
    this.later(0.09, () => this.tone({ type: "triangle", freq: 880, dur: 0.1, gain: 0.22 }));
  }

  /** Your shot connecting with a scav — a satisfying high ping. */
  hitScav(): void {
    this.tone({ type: "triangle", freq: 760, freqEnd: 320, dur: 0.09, gain: 0.28 });
  }

  /** Your shot smacking a wall — a dull, short tick. */
  hitWall(): void {
    this.noise(0.045, 0.13, "highpass", 1600);
  }

  /** Taking damage. */
  playerHurt(): void {
    this.tone({ type: "square", freq: 200, freqEnd: 70, dur: 0.16, gain: 0.32 });
  }

  /** Killing a scav — a heavier confirm. */
  scavKill(): void {
    this.tone({ type: "sine", freq: 300, freqEnd: 90, dur: 0.22, gain: 0.32 });
    this.noise(0.12, 0.2, "lowpass", 1000);
  }

  /** Grabbing loot — a bright up-blip. */
  pickup(): void {
    this.tone({ type: "triangle", freq: 520, freqEnd: 920, dur: 0.09, gain: 0.25 });
  }

  /** Extraction complete — a short rising chime. */
  extractComplete(): void {
    [523, 659, 784].forEach((f, i) =>
      this.later(i * 0.1, () => this.tone({ type: "triangle", freq: f, dur: 0.16, gain: 0.3 })),
    );
  }

  /** You died — a low descending tone. */
  playerDeath(): void {
    this.tone({ type: "sawtooth", freq: 220, freqEnd: 55, dur: 0.6, gain: 0.35 });
  }

  // ---- background ambience ------------------------------------------------

  startAmbience(): void {
    if (!this.ctx || !this.master || this.ambienceStop) return;
    const ctx = this.ctx;
    const bus = ctx.createGain();
    bus.gain.value = 0.09;
    bus.connect(this.master);

    const filter = ctx.createBiquadFilter();
    filter.type = "lowpass";
    filter.frequency.value = 340;
    filter.connect(bus);

    // Two detuned low drones for a slow neon pad.
    const oscs = [55, 82.4].map((f) => {
      const o = ctx.createOscillator();
      o.type = "sawtooth";
      o.frequency.value = f;
      o.detune.value = (Math.random() - 0.5) * 8;
      o.connect(filter);
      o.start();
      return o;
    });

    // A slow LFO drifting the filter cutoff so the pad breathes.
    const lfo = ctx.createOscillator();
    lfo.frequency.value = 0.07;
    const lfoGain = ctx.createGain();
    lfoGain.gain.value = 120;
    lfo.connect(lfoGain).connect(filter.frequency);
    lfo.start();

    this.ambienceStop = () => {
      oscs.forEach((o) => o.stop());
      lfo.stop();
    };
  }

  stopAmbience(): void {
    if (this.ambienceStop) {
      try {
        this.ambienceStop();
      } catch {
        /* context already closed */
      }
      this.ambienceStop = null;
    }
  }

  // ---- synthesis primitives ----------------------------------------------

  private tone(o: ToneOpts): void {
    if (!this.ctx || !this.master) return;
    const ctx = this.ctx;
    const t = ctx.currentTime;
    const osc = ctx.createOscillator();
    osc.type = o.type;
    if (o.detune) osc.detune.value = o.detune;
    osc.frequency.setValueAtTime(o.freq, t);
    if (o.freqEnd) osc.frequency.exponentialRampToValueAtTime(Math.max(1, o.freqEnd), t + o.dur);
    const g = ctx.createGain();
    const atk = o.attack ?? 0.005;
    g.gain.setValueAtTime(0, t);
    g.gain.linearRampToValueAtTime(o.gain, t + atk);
    g.gain.exponentialRampToValueAtTime(0.0001, t + o.dur);
    osc.connect(g).connect(this.master);
    osc.start(t);
    osc.stop(t + o.dur + 0.02);
  }

  private noise(dur: number, gain: number, filterType: BiquadFilterType, cutoff: number): void {
    if (!this.ctx || !this.master || !this.noiseBuf) return;
    const ctx = this.ctx;
    const t = ctx.currentTime;
    const src = ctx.createBufferSource();
    src.buffer = this.noiseBuf;
    const filter = ctx.createBiquadFilter();
    filter.type = filterType;
    filter.frequency.value = cutoff;
    const g = ctx.createGain();
    g.gain.setValueAtTime(gain, t);
    g.gain.exponentialRampToValueAtTime(0.0001, t + dur);
    src.connect(filter).connect(g).connect(this.master);
    src.start(t);
    src.stop(t + dur + 0.02);
  }

  private makeNoise(ctx: AudioContext, seconds: number): AudioBuffer {
    const len = Math.floor(ctx.sampleRate * seconds);
    const buf = ctx.createBuffer(1, len, ctx.sampleRate);
    const data = buf.getChannelData(0);
    for (let i = 0; i < len; i++) data[i] = Math.random() * 2 - 1;
    return buf;
  }

  private later(delay: number, fn: () => void): void {
    setTimeout(fn, delay * 1000);
  }
}
