// Diaspore's sound: small synthesised sounds, no audio files. Off until the visitor turns it on.
//
// Voices
//   tick(height, pan)  a soft wooden pluck; height 0..1 picks the note (higher on the seed, higher
//                      note), pan -1..1 places it left to right
//   drop(pan)          the seed landing: a low tone that sinks, with two light overtones
//   toggle(on)         a two-note confirmation when sound is switched on or off
// Everything runs through a short echo, a gentle lowpass and a limiter, so overlapping notes
// stay soft.

const NOTES = [146.83, 164.81, 185.0, 220.0, 246.94, 293.66, 329.63, 369.99, 440.0, 493.88, 587.33, 659.25]; // D major pentatonic

let ctx: AudioContext | null = null;
let bus: GainNode | null = null;
let enabled = false;
let lastAt = 0;
let lastNote = -1;

function graph(): AudioContext | null {
  if (ctx) return ctx;
  const AC = window.AudioContext ?? (window as unknown as { webkitAudioContext?: typeof AudioContext }).webkitAudioContext;
  if (!AC) return null;
  ctx = new AC();
  const out = ctx.createGain();
  out.gain.value = 0.6;
  const limit = ctx.createDynamicsCompressor();
  limit.threshold.value = -20;
  limit.ratio.value = 6;
  const soft = ctx.createBiquadFilter();
  soft.type = "lowpass";
  soft.frequency.value = 3000;
  bus = ctx.createGain();
  // echo: a quarter-second repeat that darkens as it fades
  const echo = ctx.createDelay(1);
  echo.delayTime.value = 0.24;
  const feedback = ctx.createGain();
  feedback.gain.value = 0.28;
  const dark = ctx.createBiquadFilter();
  dark.type = "lowpass";
  dark.frequency.value = 1400;
  const wet = ctx.createGain();
  wet.gain.value = 0.3;
  bus.connect(soft);
  bus.connect(echo);
  echo.connect(dark).connect(feedback).connect(echo);
  dark.connect(wet).connect(soft);
  soft.connect(limit).connect(out).connect(ctx.destination);
  return ctx;
}

function voice(freq: number, opts: { gain: number; pan: number; len: number; type?: OscillatorType; glideTo?: number; attack?: number }) {
  const a = graph();
  if (!a || !bus || a.state !== "running") return;
  const t = a.currentTime;
  const env = a.createGain();
  env.gain.setValueAtTime(0.0001, t);
  env.gain.linearRampToValueAtTime(opts.gain, t + (opts.attack ?? 0.006));
  env.gain.exponentialRampToValueAtTime(0.0001, t + opts.len);
  const osc = a.createOscillator();
  osc.type = opts.type ?? "triangle";
  osc.frequency.setValueAtTime(freq, t);
  if (opts.glideTo) osc.frequency.exponentialRampToValueAtTime(opts.glideTo, t + opts.len * 0.8);
  const pan = a.createStereoPanner();
  pan.pan.value = Math.max(-0.75, Math.min(0.75, opts.pan));
  osc.connect(env).connect(pan).connect(bus);
  osc.start(t);
  osc.stop(t + opts.len + 0.05);
}

export function setSound(on: boolean) {
  enabled = on;
  const a = graph();
  if (on && a?.state === "suspended") void a.resume().then(() => toggle(true));
  else toggle(on);
}

function toggle(on: boolean) {
  if (!on) {
    voice(392, { gain: 0.05, pan: 0, len: 0.18 });
    return;
  }
  voice(293.66, { gain: 0.06, pan: -0.2, len: 0.25 });
  setTimeout(() => voice(440, { gain: 0.06, pan: 0.2, len: 0.35 }), 90);
}

export function tick(height: number, pan: number, speed = 0) {
  if (!enabled) return;
  const now = performance.now();
  const n = Math.max(0, Math.min(NOTES.length - 1, Math.round(height * (NOTES.length - 1))));
  if (now - lastAt < 70 || (n === lastNote && now - lastAt < 220)) return;
  lastAt = now;
  lastNote = n;
  const gain = 0.045 + Math.min(0.05, speed * 0.003);
  voice(NOTES[n], { gain, pan, len: 0.32 });
  voice(NOTES[n] * 3, { gain: gain * 0.12, pan, len: 0.12, type: "sine" }); // a little wood in the attack
}

export function drop(pan: number) {
  if (!enabled) return;
  voice(110, { gain: 0.16, pan: pan * 0.4, len: 1.6, type: "sine", glideTo: 73.42, attack: 0.02 });
  setTimeout(() => voice(587.33, { gain: 0.04, pan, len: 1.1, type: "sine" }), 40);
  setTimeout(() => voice(880, { gain: 0.03, pan: -pan, len: 1.3, type: "sine" }), 120);
}

export function closeSound() {
  void ctx?.close();
  ctx = null;
  bus = null;
}
