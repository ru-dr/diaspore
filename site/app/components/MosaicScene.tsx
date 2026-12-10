"use client";

import { useEffect, useRef } from "react";
import { crispCell, DOT, fitCanvas, GLYPHS, keepSnapped, glyphAtlas, hash, monoFont, noise, outlineCells, PALETTE, toneOf } from "./mosaic-core";

// Small mosaic scenes for the rest of the page, in the hero's style (same cells, ramps, letters
// and outlines). Each one hints at an idea without drawing it literally:
//
//   time      a rail of clock ticks; the bright "now" mark jumps straight to the next tick with
//             work and skips the idle ones, the way Diaspore's clock skips idle time
//   network   three nodes on dotted wires trading packets; some arrive late, some twice, some
//             are lost and fall away
//   chance    one seed grows the same branching tree on every replay, then folds back to the seed
//   crash     two machines on a link; one collapses into rubble and rebuilds row by row, the
//             other flags it; the link splits and heals
//   ask       a conversation: a question, typing dots, then a longer answer
//   pin       a marker drops onto a map and rings out; a tag spells the spot's address (seed
//             and step), new on every drop: a bug with an address
//
// Tones drift, hover warms cells, a click sends a ring. Transparent; pauses off screen; under
// reduced motion each scene holds one telling frame.

export type Scene = "time" | "network" | "chance" | "crash" | "ask" | "pin";
// b: band · s: step on its ramp · q: quiet, never gets a letter or outline
type Cell = { i: number; j: number; b: number; s: number; q?: boolean };
type Box = { i: number; j: number; w: number; h: number };

// A scene returns the cells lit at time t.
type Build = (t: number) => { cells: Cell[] };

// 3×5 glyphs for the address tag
const DIGITS: Record<string, string> = {
  "0": "111101101101111",
  "1": "010110010010111",
  "2": "111001111100111",
  "3": "111001111001111",
  "4": "101101111001001",
  "5": "111100111001111",
  "6": "111100111101111",
  "7": "111001010010010",
  "8": "111101111101111",
  "9": "111101111001111",
  A: "111101111101101",
  B: "110101110101110",
  C: "111100100100111",
  D: "110101101101110",
  E: "111100111100111",
  F: "111100111100100",
  S: "111100111001111",
  T: "111010010010010",
  "-": "000000111000000",
  ":": "000010000010000",
};

function makeScene(scene: Scene, C: number, R: number, band: (i: number, j: number) => number): Build {
  const step = (i: number, j: number, base: number) => base + (hash(i * 7 + 1, j * 13 + 5) - 0.5) * 1.6;
  const ease = (x: number) => (x <= 0 ? 0 : x >= 1 ? 1 : x * x * (3 - 2 * x));

  if (scene === "time") {
    // every tick is a row two cells tall; only some ticks have work. Column 0 is the clock rail.
    const ticks = Math.floor(R / 2);
    const work = Array.from({ length: ticks }, (_, k) => (hash(k, 77) < 0.55 ? Math.floor((C - 3) * (0.3 + hash(k, 78) * 0.7)) : 0));
    const due = work.map((w, k) => (w ? k : -1)).filter((k) => k >= 0);
    const beat = 1.2;
    return (t) => {
      const n = Math.floor(t / beat) % (due.length + 2);
      const now = n < due.length ? due[n] : -1; // two beats of rest at the end, then the board resets
      const frac = (t / beat) % 1;
      const cells: Cell[] = [];
      for (let k = 0; k < ticks; k++) {
        const w = work[k];
        const done = now < 0 ? n === due.length : k < now; // first rest beat keeps the finished board
        for (const j of [k * 2, k * 2 + 1]) {
          // the rail: one mark per tick; idle ticks stay dark, the current one is bright
          cells.push({ i: 0, j, b: band(0, j), s: k === now ? 5.5 : w && (done || k < now) ? 2.2 : 0.4 });
          if (!w) continue;
          const len = done ? w : k === now ? Math.max(1, Math.round(w * ease(frac * 1.5))) : 0;
          for (let i = 0; i < len; i++) cells.push({ i: i + 2, j, b: band(i, j), s: k === now ? 4.6 + (i === len - 1 ? 1 : 0) : step(i, j, 2.5) });
        }
      }
      return { cells };
    };
  }

  if (scene === "network") {
    const nodes: Box[] = [
      { i: 1, j: 1, w: 8, h: 6 },
      { i: C - 9, j: 1, w: 8, h: 6 },
      { i: Math.floor(C / 2) - 4, j: R - 7, w: 8, h: 6 },
    ];
    const centre = (n: Box) => ({ x: n.i + n.w / 2 - 0.5, y: n.j + n.h / 2 - 0.5 });
    // the wires: dotted lines between every pair of nodes, outside the nodes themselves
    const wires: Cell[] = [];
    const inNode = (i: number, j: number) => nodes.some((n) => i >= n.i - 1 && i <= n.i + n.w && j >= n.j - 1 && j <= n.j + n.h);
    for (let a = 0; a < 3; a++)
      for (let b = a + 1; b < 3; b++) {
        const p = centre(nodes[a]);
        const q = centre(nodes[b]);
        const len = Math.ceil(Math.hypot(q.x - p.x, q.y - p.y));
        for (let s = 0; s <= len; s += 2) {
          const i = Math.round(p.x + ((q.x - p.x) * s) / len);
          const j = Math.round(p.y + ((q.y - p.y) * s) / len);
          if (!inNode(i, j)) wires.push({ i, j, b: band(i, j), s: 0.9 });
        }
      }
    return (t) => {
      const cells: Cell[] = [...wires];
      for (const n of nodes) for (let j = 0; j < n.h; j++) for (let i = 0; i < n.w; i++) cells.push({ i: n.i + i, j: n.j + j, b: band(n.i + i, n.j + j), s: step(i, j, 2.6) });
      // packets: one leaves every 0.45s; the seed decides its route and its fate
      const now = Math.floor(t / 0.45);
      for (let k = now - 10; k <= now; k++) {
        if (k < 0) continue;
        const from = nodes[Math.floor(hash(k, 1) * 3)];
        const to = nodes[(nodes.indexOf(from) + 1 + Math.floor(hash(k, 2) * 2)) % 3];
        const fate = hash(k, 3); // < .15 lost · < .3 doubled · < .45 late · else on time
        let p = (t - k * 0.45) / 2;
        if (fate >= 0.3 && fate < 0.45) p = p < 0.45 ? p : p < 0.95 ? 0.45 : p - 0.5; // waits midway
        if (p < 0 || p > 1) continue;
        const a = centre(from);
        const c = centre(to);
        const put = (q: number, s: number, fall = 0) => {
          const pi = Math.round(a.x + (c.x - a.x) * q);
          const pj = Math.round(a.y + (c.y - a.y) * q + fall);
          for (const [di, dj] of [[0, 0], [1, 0], [0, 1], [1, 1]]) cells.push({ i: pi + di, j: pj + dj, b: band(pi, pj), s });
        };
        if (fate < 0.15 && p > 0.5) {
          // lost: it drops off the wire, darkens and is gone
          const f = (p - 0.5) / 0.3;
          if (f < 1) put(0.5, 3 - f * 3, f * f * 6);
          continue;
        }
        put(p, 5.2);
        if (fate >= 0.15 && fate < 0.3 && p > 0.3) put(p - 0.16, 4.6); // the twin
      }
      return { cells };
    };
  }

  if (scene === "chance") {
    // grow the tree once from the seed: walkers step right, sometimes splitting up or down
    const born = new Map<number, number>();
    const seedJ = Math.floor(R / 2);
    let walkers = [{ j: seedJ, id: 1 }];
    let maxI = 0;
    for (let i = 1; i < C && walkers.length; i++) {
      const next: { j: number; id: number }[] = [];
      for (const w of walkers) {
        born.set(w.j * C + i, i);
        if (w.j + 1 < R) born.set((w.j + 1) * C + i, i); // two cells thick
        maxI = i;
        const h = hash(w.id, i);
        const go = (j: number, id: number) => {
          j = Math.max(0, Math.min(R - 2, j));
          if (next.some((n) => Math.abs(n.j - j) < 4)) return; // branches that meet merge, so they stay apart
          if (j !== w.j)
            for (let y = Math.min(j, w.j); y <= Math.max(j, w.j) + 1; y++) {
              born.set(y * C + i, i); // a step stays joined, two cells wide like the rest
              if (i + 1 < C) born.set(y * C + i + 1, i);
            }
          next.push({ j, id });
        };
        if (h < 0.1 && walkers.length < 6) {
          go(w.j - 3 - Math.floor(hash(w.id, i + 50) * 2), w.id * 2);
          go(w.j + 3 + Math.floor(hash(w.id, i + 60) * 2), w.id * 2 + 1);
        } else go(w.j + (h > 0.9 ? 1 : h > 0.8 ? -1 : 0), w.id);
      }
      walkers = next;
    }
    const grow = maxI / 8; // seconds to grow, then hold, then fold back to the seed
    const period = grow + 2 + 1.2;
    return (t) => {
      const ph = t % period;
      const reach = ph < grow ? ph * 8 : ph < grow + 2 ? maxI : maxI * (1 - ease((ph - grow - 2) / 1.2));
      const cells: Cell[] = [{ i: 0, j: seedJ, b: band(0, seedJ), s: 4.5 + Math.sin(t * 3) }]; // the seed
      for (const [q, at] of born) {
        if (at > reach) continue; // "at" is the step that grew the cell, which can sit a column behind it
        const i = q % C;
        const j = Math.floor(q / C);
        cells.push({ i, j, b: band(i, j), s: ph < grow && at > reach - 2 ? 5.4 : step(i, j, 3.2 - (i / maxI) * 1.2) });
      }
      return { cells };
    };
  }

  if (scene === "crash") {
    const w = Math.max(6, Math.floor(C * 0.3));
    const h = Math.max(5, Math.floor(R * 0.5));
    const A: Box = { i: 1, j: Math.floor((R - h) / 2), w, h };
    const B: Box = { i: C - w - 1, j: A.j, w, h };
    const linkJ = A.j + Math.floor(h / 2);
    return (t) => {
      // 0–2 steady · 2–3.2 A collapses · 3.2–4.2 rubble · 4.2–5.6 A rebuilds row by row · then steady
      const ph = t % 7.5;
      const cells: Cell[] = [];
      for (let j = 0; j < h; j++)
        for (let i = 0; i < w; i++) {
          const x = A.i + i;
          let y = A.j + j;
          let s = step(i, j, 2.6);
          if (ph > 2 && ph < 4.2) {
            const f = ease((ph - 2) / 1.2);
            const floor = R - 1 - Math.floor(hash(i, j) * 3); // rubble piles up along the bottom
            y = Math.round(y + (floor - y) * f * (0.6 + hash(i + 3, j) * 0.4));
            s = 2.4 - f * 2.2;
            if (ph > 3.2 && hash(i + 9, j) < 0.4) continue; // pieces lost while it is down
          } else if (ph >= 4.2 && ph < 5.6) {
            const built = ((ph - 4.2) / 1.4) * h; // rebuilt from the bottom up
            if (h - 1 - j > built) continue;
            if (h - 1 - j > built - 1.5) s = 5.2;
          }
          cells.push({ i: x, j: y, b: band(x, y), s });
        }
      // B keeps running; while A is down, its edge facing A flags it
      const alarm = ph > 2.2 && ph < 5.6;
      for (let j = 0; j < h; j++)
        for (let i = 0; i < w; i++) {
          const x = B.i + i;
          const y = B.j + j;
          cells.push({ i: x, j: y, b: band(x, y), s: alarm && i === 0 && Math.floor(t * 4) % 2 ? 5.4 : step(i, j, 2.6) });
        }
      // the link: it splits while the network partitions, then heals
      const split = ph > 0.8 && ph < 2;
      const mid = (A.i + A.w + B.i) / 2;
      for (let i = A.i + A.w; i < B.i; i++) {
        if (split && Math.abs(i - mid) < 2.5) continue;
        const nearGap = split && Math.abs(i - mid) < 4;
        cells.push({ i, j: linkJ, b: band(i, linkJ), s: nearGap ? 0.6 : 3.8 });
      }
      return { cells };
    };
  }

  if (scene === "ask") {
    // each bubble holds lines of darker "words", typed in left to right
    const bw = Math.max(10, Math.floor(C * 0.62));
    const qh = Math.max(5, Math.floor(R * 0.28) | 1);
    const ah = Math.max(7, Math.floor(R * 0.42) | 1);
    const Q: Box = { i: 0, j: 1, w: bw, h: qh };
    const A: Box = { i: C - bw, j: Q.j + qh + 3, w: bw, h: ah };
    const T3: Box = { i: C - 11, j: A.j, w: 11, h: 4 };
    // every other row: runs of 2–6 cells with one-cell gaps, the last line short
    const words = (b: Box, seed: number) => {
      const set = new Set<number>();
      for (let j = 2; j < b.h - 2; j += 2) {
        const end = j >= b.h - 4 ? b.w * (0.35 + hash(seed, j) * 0.3) : b.w - 2;
        for (let i = 2, k = 0; i < end; k++) {
          const len = 2 + Math.floor(hash(seed + k, j * 7) * 5);
          for (let x = i; x < Math.min(i + len, end); x++) set.add(j * C + x);
          i += len + 1;
        }
      }
      return set;
    };
    const qWords = words(Q, 11);
    const aWords = words(A, 29);
    const bubble = (b: Box, tail: "left" | "right", base: number, fill: number, text: Set<number>, cells: Cell[]) => {
      for (let j = 0; j < b.h; j++)
        for (let i = 0; i < b.w; i++) {
          const corner = (j === 0 || j === b.h - 1) && (i === 0 || i === b.w - 1);
          if (corner || i > b.w * fill) continue; // squared-off corners, filled left to right
          const word = text.has(j * C + i);
          cells.push({ i: b.i + i, j: b.j + j, b: band(b.i + i, b.j + j), s: word ? base - 2.6 : base + (hash(i * 7 + 1, j * 13 + 5) - 0.5) * 0.7, q: word });
        }
      if (fill >= 1) {
        // the tail, on the speaker's side
        const ti = tail === "left" ? b.i + 2 : b.i + b.w - 3;
        const dx = tail === "left" ? -1 : 1;
        cells.push({ i: ti, j: b.j + b.h, b: band(ti, b.j + b.h), s: base });
        cells.push({ i: ti + dx, j: b.j + b.h, b: band(ti, b.j + b.h), s: base });
        cells.push({ i: ti + dx * 2, j: b.j + b.h + 1, b: band(ti, b.j + b.h), s: base });
      }
    };
    return (t) => {
      const ph = t % 8; // 0–1 question · 1–3 typing · 3–4.4 answer · hold · fade
      const cells: Cell[] = [];
      if (ph < 7.4) bubble(Q, "left", 3.4, ease(ph / 1), qWords, cells);
      if (ph > 1.2 && ph < 3) {
        // typing: three dots pulsing in turn in a small bubble
        for (let j = 0; j < T3.h; j++)
          for (let i = 0; i < T3.w; i++) {
            if ((j === 0 || j === T3.h - 1) && (i === 0 || i === T3.w - 1)) continue;
            const d = (i - 2) / 3;
            const dot = j >= 1 && j <= 2 && i >= 2 && i <= 8 && (i - 2) % 3 < 2;
            const on = dot && Math.floor(t * 3) % 3 === Math.floor(d);
            cells.push({ i: T3.i + i, j: T3.j + j, b: band(T3.i + i, T3.j), s: dot ? (on ? -0.6 : 1.8) : 4.2, q: true });
          }
      }
      if (ph >= 3 && ph < 7.4) bubble(A, "right", 4, ease((ph - 3) / 1.4), aWords, cells);
      return { cells };
    };
  }

  // pin
  const PIN = [".XXXXX.", "XXXXXXX", "XX...XX", "XX...XX", "XXXXXXX", ".XXXXX.", "..XXX..", "..XXX..", "...X..."];
  const HEX = "0123456789ABCDEF";
  const hex = (n: number, salt: number, len: number) => Array.from({ length: len }, (_, k) => HEX[Math.floor(hash(n * 31 + k, salt) * 16)]).join("");
  let addrN = -1;
  let addrText = "";
  // the longest form that fits the width: S<seed>-T<step>, <seed>-<step>, or the seed alone
  const addressFor = (n: number) => {
    if (n !== addrN) {
      const seed = hex(n, 5, 7);
      const step = hex(n, 9, 4);
      addrN = n;
      addrText = [`S${seed}-T${step}`, `${seed}-${step}`, seed].find((a) => a.length * 4 - 1 <= C - 2) ?? seed;
    }
    return addrText;
  };
  const sc = Math.max(1, Math.floor(R / 16));
  const pw = 7 * sc;
  const ph0 = PIN.length * sc;
  const plate: Box = { i: 0, j: R - 8, w: C, h: 7 };
  const mapH = plate.j - 1;
  const ti = Math.floor(C * 0.58);
  const tj = Math.floor(mapH * 0.62);
  // the map fills every cell: green land, violet water, a light coast
  const map: Cell[] = [];
  for (let j = 0; j < mapH; j++)
    for (let i = 0; i < C; i++) {
      const v = 0.7 * noise(i * 0.09 + 3.1, j * 0.13 + 7.7) + 0.3 * noise(i * 0.27 + 11, j * 0.33 + 2);
      const land = v > 0.5;
      map.push({ i, j, b: land ? 0 : 1, s: Math.abs(v - 0.5) < 0.035 ? 4.6 : land ? step(i, j, 2.2 + (v - 0.5) * 6) : step(i, j, 1.4) });
    }
  return (t) => {
    const ph = t % 7; // 0–0.9 drop · ring · tag · hold · 6.2–7 lift away
    const addr = addressFor(Math.floor(t / 7));
    const over: Cell[] = [];
    const drop = ph < 0.9 ? 1 - ease(ph / 0.9) : ph > 6.2 ? ease((ph - 6.2) / 0.8) : 0;
    const bounce = ph > 0.9 && ph < 1.3 ? Math.sin(((ph - 0.9) / 0.4) * Math.PI) * sc * 1.5 : 0;
    const top = Math.round(tj - ph0 + 1 - drop * (tj + 2) - bounce);
    const left = ti - Math.floor(pw / 2);
    PIN.forEach((row, r) =>
      [...row].forEach((ch, c) => {
        const hole = r >= 2 && r <= 3 && c >= 2 && c <= 4;
        if (ch !== "X" && !hole) return;
        for (let a = 0; a < sc; a++)
          for (let b = 0; b < sc; b++)
            over.push({ i: left + c * sc + a, j: top + r * sc + b, b: 2, s: hole ? 7 : r < 1 || (c === 0 && r < 5) ? 4.2 : 3, q: true });
      }),
    );
    if (ph > 1 && ph < 6.2) {
      // the plate opens, the address types in across the full width
      const open = ease((ph - 1) / 0.45);
      if (open > 0) {
        const gaps = addr.length - 1;
        const spare = C - 2 - (addr.length * 4 - 1);
        const typed = Math.floor((ph - 1.45) * 10);
        const ink = new Set<number>();
        for (let d = 0; d < Math.min(typed, addr.length); d++) {
          const g = DIGITS[addr[d]];
          const x = 1 + d * 4 + Math.round((spare * d) / Math.max(1, gaps));
          for (let r = 0; r < 5; r++) for (let c = 0; c < 3; c++) if (g[r * 3 + c] === "1") ink.add((plate.j + 1 + r) * C + x + c);
        }
        const w = Math.max(1, Math.round(plate.w * open));
        const x0 = plate.i + Math.floor((plate.w - w) / 2);
        for (let j = plate.j; j < plate.j + plate.h; j++)
          for (let i = x0; i < x0 + w; i++) over.push({ i, j, b: 2, s: ink.has(j * C + i) ? -3 : 7, q: true });
      }
    }
    const taken = new Set(over.map((c) => c.j * C + c.i));
    const ringR = ph > 0.9 && ph < 3.2 ? (ph - 0.9) * Math.max(C, R) * 0.45 : -10;
    const cells: Cell[] = [];
    for (const m of map) {
      if (taken.has(m.j * C + m.i)) continue;
      cells.push(Math.abs(Math.hypot(m.i - ti, (m.j - tj) * 1.2) - ringR) < 1.4 ? { ...m, s: 5.6 } : m);
    }
    return { cells: cells.concat(over) };
  };
}

export function MosaicScene({ scene, band = "mix", cell = 12, className = "" }: { scene: Scene; band?: 0 | 1 | 2 | "mix"; cell?: number; className?: string }) {
  const ref = useRef<HTMLCanvasElement>(null);

  useEffect(() => {
    const canvas = ref.current;
    if (!canvas) return;
    const ctx = canvas.getContext("2d");
    if (!ctx) return;
    const reduced = matchMedia("(prefers-reduced-motion: reduce)").matches;

    let W = 0;
    let H = 0;
    let dpr = 1;
    let T = cell;
    let C = 0;
    let R = 0;
    let build: Build = () => ({ cells: [] });
    let heat = new Float32Array(0);
    let atlas: HTMLCanvasElement | null = null;
    let atlasTile = 0;
    const rings: { x: number; y: number; t: number }[] = [];
    const T0 = performance.now();
    let prev = T0;
    let clock = 0;
    let raf = 0;
    let visible = false;
    const buckets = PALETTE.map(() => [] as Cell[]);

    const layout = () => {
      ({ W, H, dpr } = fitCanvas(canvas));
      if (!W || !H) return;
      T = crispCell(Math.max(6, Math.min(cell, W / 42)), dpr); // small screens get smaller cells, never fewer than ~42 across
      C = Math.floor(W / T);
      R = Math.floor(H / T);
      heat = new Float32Array(C * R);
      const bandAt = (i: number, j: number) =>
        band === "mix" ? Math.max(0, Math.min(2, Math.floor((i / C + (hash(i, j) - 0.5) * 0.12) * 3))) : band;
      build = makeScene(scene, C, R, bandAt);
      ({ atlas, tile: atlasTile } = glyphAtlas(T, dpr, monoFont()));
    };

    const frame = (ms: number) => {
      raf = 0;
      if (!W || !C) return;
      const now = (ms - T0) / 1000;
      const dt = Math.min(0.05, Math.max(0, (ms - prev) / 1000));
      prev = ms;
      if (!reduced) clock += dt;
      const t = reduced ? 4.7 : clock; // reduced motion: one frame that tells the story
      const decay = Math.exp(-dt * 1.3);
      let busy = false;
      for (let q = 0; q < heat.length; q++) {
        heat[q] *= decay;
        if (heat[q] > 0.02) busy = true;
        else heat[q] = 0;
      }
      while (rings.length && now - rings[0].t > 2.4) rings.shift();
      const ox = Math.floor((W - C * T) / 2 / (1 / dpr)) / dpr;
      const oy = Math.floor((H - R * T) / 2 / (1 / dpr)) / dpr;

      const { cells } = build(t);
      for (const b of buckets) b.length = 0;
      const speed = Math.max(W, H) * 0.5;
      const tone = new Int8Array(cells.length).fill(-1);
      for (let ci = 0; ci < cells.length; ci++) {
        const c = cells[ci];
        if (c.i < 0 || c.j < 0 || c.i >= C || c.j >= R) continue;
        const x = c.i * T + T / 2;
        const y = c.j * T + T / 2;
        const n = noise(x / (T * 5.5) + t * 0.12, y / (T * 5.5) - t * 0.07);
        let w = 0;
        for (const r of rings) {
          const age = now - r.t;
          const d = Math.hypot(x + ox - r.x, y + oy - r.y) - age * speed;
          w += Math.exp((-d * d) / (2 * (T * 2.6) ** 2)) * (1 - age / 2.4);
        }
        const k = toneOf(c.b, c.s + (n - 0.5) * 1.2 + heat[c.j * C + c.i], Math.min(1, w));
        tone[ci] = k;
        buckets[k].push(c);
      }

      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
      ctx.clearRect(0, 0, W, H);
      ctx.translate(ox, oy);
      for (let k = 0; k < PALETTE.length; k++) {
        if (!buckets[k].length) continue;
        ctx.fillStyle = PALETTE[k];
        for (const c of buckets[k]) ctx.fillRect(c.i * T, c.j * T, T, T);
      }
      const lw = Math.max(1, Math.round(dpr)) / dpr; // one device pixel line
      // letters and thin outlines, on every tone but the darkest, chosen by the cell's place
      const boxed: [number, number][] = [];
      const spin = Math.floor(now * 7);
      for (let ci = 0; ci < cells.length; ci++) {
        const c = cells[ci];
        const k = tone[ci];
        if (k < 0 || k % 7 === 0 || c.q) continue;
        const h = hash(c.i * 7 + 3, c.j * 13 + 1);
        const x = c.i * T;
        const y = c.j * T;
        if (hash(c.i * 5 + 11, c.j * 3 + 7) > 0.9) boxed.push([c.i, c.j]);
        if (!atlas || h > 0.22) continue;
        let g = h > 0.2 ? DOT : Math.floor(hash(c.i + 91, c.j + 17) * GLYPHS.length);
        if (heat[c.j * C + c.i] > 0.4) g = (g + spin * 5) % GLYPHS.length;
        ctx.drawImage(atlas, g * atlasTile, 0, atlasTile, atlasTile, x, y, T, T);
      }
      outlineCells(ctx, boxed, T, lw);

      if (visible && (!reduced || busy || rings.length)) raf = requestAnimationFrame(frame);
    };
    const kick = () => {
      if (!raf && visible) {
        prev = performance.now();
        raf = requestAnimationFrame(frame);
      }
    };

    let last: { x: number; y: number } | null = null;
    const local = (e: PointerEvent) => {
      const r = canvas.getBoundingClientRect();
      return { x: e.clientX - r.left, y: e.clientY - r.top };
    };
    const onMove = (e: PointerEvent) => {
      if (e.pointerType === "touch" || !C) return;
      const p = local(e);
      const was = last ?? p;
      const dist = Math.hypot(p.x - was.x, p.y - was.y);
      const amt = 0.6 + Math.min(1.3, dist * 0.035);
      const R2 = 4.5;
      const ci = Math.floor(p.x / T);
      const cj = Math.floor(p.y / T);
      for (let j = cj - 5; j <= cj + 5; j++)
        for (let i = ci - 5; i <= ci + 5; i++) {
          if (i < 0 || j < 0 || i >= C || j >= R) continue;
          const d = Math.hypot(i - ci, j - cj) / R2;
          if (d < 1) heat[j * C + i] = Math.min(2.4, heat[j * C + i] + amt * 0.35 * (1 - d) ** 2);
        }
      last = p;
      kick();
    };
    const onLeave = () => {
      last = null;
    };
    const onUp = (e: PointerEvent) => {
      const p = local(e);
      rings.push({ x: p.x, y: p.y, t: (performance.now() - T0) / 1000 });
      kick();
    };

    const ro = new ResizeObserver(() => {
      layout();
      kick();
    });
    ro.observe(canvas.parentElement ?? canvas);
    const io = new IntersectionObserver(([e]) => {
      visible = e.isIntersecting;
      if (visible) kick();
    });
    io.observe(canvas);
    document.fonts?.ready.then(() => {
      layout();
      kick();
    });
    canvas.addEventListener("pointermove", onMove);
    canvas.addEventListener("pointerleave", onLeave);
    canvas.addEventListener("pointerup", onUp);
    const unsnap = keepSnapped(canvas, () => dpr);
    return () => {
      unsnap();
      cancelAnimationFrame(raf);
      ro.disconnect();
      io.disconnect();
      canvas.removeEventListener("pointermove", onMove);
      canvas.removeEventListener("pointerleave", onLeave);
      canvas.removeEventListener("pointerup", onUp);
    };
  }, [scene, band, cell]);

  return <canvas ref={ref} aria-hidden="true" className={`block cursor-crosshair touch-pan-y ${className}`} />;
}
