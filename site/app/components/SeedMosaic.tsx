"use client";

import { useEffect, useRef } from "react";
import { SEED_BARS, SEED_GRADIENT, SEED_VIEWBOX } from "./seed-geometry";
import { clamp, crispCell, DOT, fitCanvas, GLYPHS, keepSnapped, glyphAtlas, hash, INK, monoFont, noise, outlineCells, PALETTE, toneOf } from "./mosaic-core";
import { drop, tick } from "./sfx";

// The hero print: the seed set as a living mosaic.
//
// Two layers of square cells. A fine layer (half a tile) gives the seed its soft silhouette; on
// top, tiles fill wherever three or more fine cells are set. Each cell has a resting place on a
// seven-step ramp, dark to light, inside its band of the seed (green head, amber stalk, coral
// base). A slow field of noise drifts across the print and moves every cell a step or two up or
// down its ramp, so the squares keep changing while you watch. Every mark row is three rows of
// tiles, so rows stay clock ticks and never drift sideways.
//
// The pappus sits along the head as bubbles on springs: still until something pushes them.
// Two pieces lie over the print and can be dragged: a thin Ink frame, under which the seed
// drops into shadow and shows bare (no letters, every outline bubble), and a solid violet block,
// under which it shows as a heat map with blue bubbles.
//
// Play: hover warms cells (they climb the ramp, letters spin) and pushes the bubbles aside; a click
// sends a ring through the seed that lights the cells it passes. Left alone, the print plays with
// itself. All of it is placed by one seed (8837421), so the print is the same on every visit.

const BLOCK = "#5F3AAF"; // the solid block, where the seed shows as a heat map
const BLOCK_HOT = "#EC913C";
const BLOCK_BUBBLE = "#2F6FE6";

// Motion, in seconds. Tuned slow on purpose: the print breathes, it does not flicker.
const DRIFT = 0.07; // how fast the tone field moves
const COOL = 1.3; // heat decays as exp(-dt * COOL)
const WAVE_LIFE = 2.8;
const AUTO_AFTER = 3.5; // seconds of stillness before the print plays with itself
const AUTO_PULSE = 11;

type Bubble = { hx: number; hy: number; x: number; y: number; vx: number; vy: number; r: number; k: number; head: boolean };
// A rectangle laid over the print: bx/by its resting place, dx/dy where it was dragged to.
type Rect = { bx: number; by: number; dx: number; dy: number; x: number; y: number; w: number; h: number };
type Wave = { x: number; y: number; t: number };

// The mark's fronds and stalk meet only near its centre, so at this cell size a few pieces of the
// print float apart, or touch only at a frayed corner. Pieces are found on the tile grid (a tile
// counts when three of its four fine cells are on, neighbours by edge only), and each one is tied
// to the main mass by a line one tile wide along the shortest gap: enough to link, no more.
// Specks under four tiles are left alone.
function bridgeIslands(on: Uint8Array, FC: number, FR: number) {
  const TCn = FC >> 1;
  const TRn = FR >> 1;
  const n = TCn * TRn;
  const fine = (ti: number, tj: number) => [2 * tj * FC + 2 * ti, 2 * tj * FC + 2 * ti + 1, (2 * tj + 1) * FC + 2 * ti, (2 * tj + 1) * FC + 2 * ti + 1];
  const full = new Uint8Array(n);
  for (let q = 0; q < n; q++) {
    const c = fine(q % TCn, (q / TCn) | 0).reduce((s, f) => s + on[f], 0);
    if (c >= 3) full[q] = 1;
  }
  const label = new Int32Array(n).fill(-1);
  const sizes: number[] = [];
  const queue = new Int32Array(n);
  const near = (p: number, visit: (q: number) => boolean | void) => {
    const i = p % TCn;
    const j = (p / TCn) | 0;
    if (i > 0 && visit(p - 1)) return;
    if (i < TCn - 1 && visit(p + 1)) return;
    if (j > 0 && visit(p - TCn)) return;
    if (j < TRn - 1) visit(p + TCn);
  };
  for (let s = 0; s < n; s++) {
    if (!full[s] || label[s] >= 0) continue;
    const id = sizes.length;
    let head = 0;
    let tail = 0;
    queue[tail++] = s;
    label[s] = id;
    while (head < tail)
      near(queue[head++], (q) => {
        if (full[q] && label[q] < 0) {
          label[q] = id;
          queue[tail++] = q;
        }
      });
    sizes.push(tail);
  }
  if (sizes.length < 2) return;
  const main = sizes.indexOf(Math.max(...sizes));
  const joined = new Uint8Array(sizes.length);
  joined[main] = 1;
  const from = new Int32Array(n);
  for (let round = 0; round < sizes.length; round++) {
    // grow outward from everything joined so far; the first piece reached is the nearest
    from.fill(-2);
    let head = 0;
    let tail = 0;
    for (let p = 0; p < n; p++)
      if (label[p] >= 0 && joined[label[p]]) {
        from[p] = -1;
        queue[tail++] = p;
      }
    let hit = -1;
    while (head < tail && hit < 0) {
      const p = queue[head++];
      near(p, (q) => {
        if (from[q] !== -2) return;
        from[q] = p;
        if (label[q] >= 0 && sizes[label[q]] >= 4) {
          hit = q;
          return true;
        }
        queue[tail++] = q;
      });
    }
    if (hit < 0) return;
    joined[label[hit]] = 1;
    for (let p = from[hit]; p >= 0 && from[p] !== -1; p = from[p]) {
      label[p] = main;
      for (const f of fine(p % TCn, (p / TCn) | 0)) on[f] = 1;
    }
  }
}

/** at: the seed's centre as a fraction of the width; size: its height as a fraction of the print's. Both optional (posters use them). */
export function SeedMosaic({ className = "", at, size }: { className?: string; at?: number; size?: number }) {
  const ref = useRef<HTMLCanvasElement>(null);

  useEffect(() => {
    const canvas = ref.current;
    if (!canvas) return;
    const ctx = canvas.getContext("2d");
    if (!ctx) return;
    const reduced = matchMedia("(prefers-reduced-motion: reduce)").matches;

    // geometry
    let W = 0;
    let H = 0;
    let dpr = 1;
    let T = 12; // tile size, px
    let F = 6; // fine cell size, px
    let TC = 0; // tile grid columns
    let box = { x0: 0, y0: 0, x1: 0, y1: 0 }; // the seed's bounds, for the autopilot

    // fine cells: position, band, resting step, owning tile
    let fx = new Float32Array(0);
    let fy = new Float32Array(0);
    let fBand = new Uint8Array(0);
    let fStep = new Float32Array(0);
    let fTile = new Int32Array(0);
    // tiles that hold any seed (active) and tiles drawn whole (solid)
    let active = new Int32Array(0);
    let solid = new Int32Array(0);
    let tBand = new Uint8Array(0);
    let tStep = new Float32Array(0);
    let tJit = new Float32Array(0);
    let tFlag = new Uint8Array(0); // 1 letter · 2 outline · 4 dot · 8 live
    let tGlyph = new Uint8Array(0);
    let tHash = new Float32Array(0);
    // per-tile live fields
    let heat = new Float32Array(0);
    let off = new Float32Array(0);
    let wv = new Float32Array(0);
    let shown = new Uint8Array(0);
    // draw buckets, one per palette colour, so each colour is one fillStyle change
    let bucketF: Int32Array[] = [];
    let bucketT: Int32Array[] = [];
    const countF = new Int32Array(PALETTE.length);
    const countT = new Int32Array(PALETTE.length);

    let bubbles: Bubble[] = [];
    let frameR: Rect = { bx: 0, by: 0, dx: 0, dy: 0, x: 0, y: 0, w: 0, h: 0 }; // the thin white frame
    let blockR: Rect = { ...frameR }; // the solid block
    let inside = new Uint8Array(0); // per tile: 0 open · 1 under the frame · 2 under the block
    const waves: Wave[] = [];
    let atlas: HTMLCanvasElement | null = null;
    let atlasTile = 0;
    let mono = "ui-monospace, monospace";

    // time
    const T0 = performance.now();
    let prev = T0;
    let clock = 0; // the tone field's own time; frozen under reduced motion
    let lastTouch = -1e9;
    let lastAuto = 0;
    let raf = 0;
    let visible = true;
    const pointer = { x: 0, y: 0, on: false };

    const readTheme = () => {
      mono = monoFont();
    };

    // Letters are drawn once into an atlas, then stamped.
    const buildAtlas = () => {
      ({ atlas, tile: atlasTile } = glyphAtlas(T, dpr, mono));
    };

    const layout = () => {
      ({ W, H, dpr } = fitCanvas(canvas));
      if (!W || !H) return;
      const narrow = W < 640;

      // The seed fills the frame, centred, cropped a little at the base.
      const [vx, , vw, vh] = SEED_VIEWBOX;
      const seedH = size ? H * size : narrow ? Math.min(H * 1.06, W * 1.3) : Math.min(H * 1.28, W * 0.98);
      const k = seedH / vh;
      T = crispCell((14.25 * k) / 3, dpr); // three tiles per mark row, whole device pixels so cells stay crisp
      F = T / 2;
      // on a wide print the seed stands right of centre, leaving the left for the headline
      const cxSeed = W * (at ?? (W / H > 1.3 ? 0.64 : 0.5));
      const ox = cxSeed - (vw * k) / 2 - vx * k;
      const oyRaw = H * (narrow ? 0.09 : 0.07) - SEED_GRADIENT.y1 * k;
      // snap the first mark row to a tile edge, so every mark row is exactly three rows of tiles
      const oy = Math.round((oyRaw + SEED_GRADIENT.y1 * k) / T) * T - SEED_GRADIENT.y1 * k;

      const FC = Math.ceil(W / F) + 2;
      const FR = Math.ceil(H / F) + 2;
      TC = Math.ceil(FC / 2);
      const TR = Math.ceil(FR / 2);
      const on = new Uint8Array(FC * FR);

      // Bars in one row that nearly touch are bridged, so the seed reads as one mass.
      const byRow = new Map<number, [number, number][]>();
      for (const [bx, by, bw] of SEED_BARS) {
        if (!byRow.has(by)) byRow.set(by, []);
        byRow.get(by)!.push([bx, bx + bw]);
      }
      for (const [by, list] of byRow) {
        list.sort((a, b) => a[0] - b[0]);
        const spans: [number, number][] = [];
        let [a0, a1] = list[0];
        for (const [b0, b1] of list.slice(1)) {
          if (b0 - a1 < 4) a1 = Math.max(a1, b1); // only bars that nearly touch merge: fronds stay slim and apart
          else {
            spans.push([a0, a1]);
            [a0, a1] = [b0, b1];
          }
        }
        spans.push([a0, a1]);
        const y0 = oy + (by - 2.125) * k;
        const y1 = oy + (by + 12.125) * k; // the full row pitch: rows sit flush, no gaps
        for (const [s0, s1] of spans) {
          // the head's fronds stay slim; the stalk and base get more body
          const pad = (by - SEED_GRADIENT.y1) / (SEED_GRADIENT.y2 - SEED_GRADIENT.y1) > 0.42 ? 4 : 0.5;
          const x0 = ox + (s0 - pad) * k;
          const x1 = ox + (s1 + pad) * k;
          for (let j = Math.max(0, Math.floor(y0 / F)); j < Math.min(FR, Math.ceil(y1 / F)); j++) {
            const cy = (j + 0.5) * F;
            if (cy < y0 || cy > y1) continue;
            for (let i = Math.max(0, Math.floor(x0 / F)); i < Math.min(FC, Math.ceil(x1 / F)); i++) {
              const cx = (i + 0.5) * F;
              // ragged ends: the fine layer frays a little at each end of a bar
              const fray = (hash(i + 31, j + 7) - 0.5) * F * 0.6;
              if (cx >= x0 + fray && cx <= x1 - fray) on[j * FC + i] = 1;
            }
          }
        }
      }

      bridgeIslands(on, FC, FR);

      const gy1 = oy + SEED_GRADIENT.y1 * k;
      const gy2 = oy + SEED_GRADIENT.y2 * k;
      // Band by height, with the borders dithered so the hues interleave rather than cut.
      const bandAt = (x: number, y: number) => {
        const t = (y - gy1) / (gy2 - gy1) + (hash(x | 0, y | 0) - 0.5) * 0.12;
        return t < 0.38 ? 0 : t < 0.7 ? 1 : 2;
      };
      // Resting step on the ramp: mostly the middle, pockets of dark, a few lights.
      const stepAt = (x: number, y: number) => {
        const n = 0.65 * noise(x / (T * 7), y / (T * 7)) + 0.35 * noise(x / (T * 2.2) + 40, y / (T * 2.2));
        return clamp(((n - 0.22) / 0.56) * 5.4 + (hash((x * 3) | 0, (y * 5) | 0) - 0.5) * 1.4, 0, 5.4);
      };

      const tCount = new Uint8Array(TC * TR);
      const xs: number[] = [];
      const ys: number[] = [];
      const bs: number[] = [];
      const ss: number[] = [];
      const ts: number[] = [];
      box = { x0: W, y0: H, x1: 0, y1: 0 };
      for (let j = 0; j < FR; j++)
        for (let i = 0; i < FC; i++) {
          if (!on[j * FC + i]) continue;
          const x = i * F;
          const y = j * F;
          const q = (j >> 1) * TC + (i >> 1);
          xs.push(x);
          ys.push(y);
          bs.push(bandAt(x + F / 2, y + F / 2));
          ss.push(stepAt(x + F / 2, y + F / 2));
          ts.push(q);
          tCount[q]++;
          box = { x0: Math.min(box.x0, x), y0: Math.min(box.y0, y), x1: Math.max(box.x1, x), y1: Math.max(box.y1, Math.min(H, y)) };
        }
      fx = Float32Array.from(xs);
      fy = Float32Array.from(ys);
      fBand = Uint8Array.from(bs);
      fStep = Float32Array.from(ss);
      fTile = Int32Array.from(ts);

      const act: number[] = [];
      const sol: number[] = [];
      for (let q = 0; q < TC * TR; q++) {
        if (tCount[q]) act.push(q);
        if (tCount[q] >= 3) sol.push(q);
      }
      active = Int32Array.from(act);
      solid = Int32Array.from(sol);
      const N = TC * TR;
      tBand = new Uint8Array(N);
      tStep = new Float32Array(N);
      tJit = new Float32Array(N);
      tFlag = new Uint8Array(N);
      tGlyph = new Uint8Array(N);
      tHash = new Float32Array(N);
      heat = new Float32Array(N);
      off = new Float32Array(N);
      wv = new Float32Array(N);
      shown = new Uint8Array(N);
      inside = new Uint8Array(N);
      for (const q of act) {
        const i = q % TC;
        const j = (q / TC) | 0;
        const x = i * T + T / 2;
        const y = j * T + T / 2;
        tBand[q] = bandAt(x, y);
        tStep[q] = stepAt(x, y);
        tHash[q] = hash(i * 7 + 3, j * 13 + 1);
        const b = hash(i * 5 + 11, j * 3 + 7);
        tJit[q] = (b - 0.5) * 0.9;
        tGlyph[q] = Math.floor(hash(i + 91, j + 17) * GLYPHS.length);
        let f = 0;
        if (tHash[q] < 0.55) f |= 1;
        if (noise(i * 0.38 + 4, j * 0.38) > 0.62 && b > 0.3) f |= 2;
        if (b > 0.97) f |= 4;
        if (hash(i + 5, j + 55) < 0.15) f |= 8;
        tFlag[q] = f;
      }
      bucketF = PALETTE.map(() => new Int32Array(fx.length));
      bucketT = PALETTE.map(() => new Int32Array(solid.length));

      // Bubbles on the seed's outline. The pappus ones along the head always show; the rest
      // appear only under the frame and the block.
      const has = (i: number, j: number) => i >= 0 && j >= 0 && i < FC && j < FR && on[j * FC + i] === 1;
      const headEnd = gy1 + (gy2 - gy1) * 0.42;
      bubbles = [];
      for (let j = 0; j < FR; j++)
        for (let i = 0; i < FC; i++) {
          if (!has(i, j)) continue;
          if (has(i - 1, j) && has(i + 1, j) && has(i, j - 1) && has(i, j + 1)) continue;
          const h = hash(i * 3 + 1, j * 7 + 5);
          if (h > 0.4) continue;
          const g = hash(i + 200, j + 300);
          const hx = (i + 0.5) * F + (g - 0.5) * F;
          const hy = (j + 0.5) * F + (hash(i + 9, j + 2) - 0.5) * F;
          bubbles.push({ hx, hy, x: hx, y: hy, vx: 0, vy: 0, r: F * (0.35 + 1.1 * Math.pow(g, 2.4)), k: 0, head: hy < headEnd && h < 0.18 });
        }

      // The frame sits over the upper right of the head; the block overlaps its lower right edge.
      const bw = box.x1 - box.x0;
      const bh = box.y1 - box.y0;
      const place = (x: number, y: number, w: number, h: number): Rect => {
        const bx = clamp(x, T, W - w - T);
        const by = clamp(y, T, H - h - T);
        return { bx, by, dx: 0, dy: 0, x: bx, y: by, w, h };
      };
      frameR = place(box.x0 + bw * 0.4, box.y0 - T * 1.5, bw * 0.48, bh * 0.5);
      blockR = place(box.x0 + bw * 0.74, box.y0 + bh * 0.3, Math.max(T * 10, bw * 0.24), Math.max(T * 12, bh * 0.26));
      buildAtlas();
    };

    const waveSpeed = () => Math.max(W, H) * 0.34;
    const waveAt = (x: number, y: number, now: number) => {
      let w = 0;
      const speed = waveSpeed();
      const s2 = 2 * (T * 3) ** 2;
      for (const v of waves) {
        const age = now - v.t;
        if (age > WAVE_LIFE) continue;
        const d = Math.hypot(x - v.x, y - v.y) - age * speed;
        w += Math.exp((-d * d) / s2) * (1 - age / WAVE_LIFE) ** 1.5;
      }
      return w;
    };

    const inR = (r: Rect, x: number, y: number) => x >= r.x && x <= r.x + r.w && y >= r.y && y <= r.y + r.h;

    const addHeat = (x: number, y: number, amount: number, radius: number) => {
      const ci = Math.floor(x / T);
      const cj = Math.floor(y / T);
      const R = Math.ceil(radius / T);
      for (let j = cj - R; j <= cj + R; j++)
        for (let i = ci - R; i <= ci + R; i++) {
          if (i < 0 || j < 0 || i >= TC) continue;
          const q = j * TC + i;
          if (q >= heat.length) continue;
          const d = Math.hypot(i * T + T / 2 - x, j * T + T / 2 - y) / radius;
          if (d >= 1) continue;
          const f = 1 - d;
          heat[q] = Math.min(2.4, heat[q] + amount * f * f);
        }
    };

    const pulse = (x: number, y: number, now: number) => {
      waves.push({ x, y, t: now });
      if (waves.length > 6) waves.shift();
    };

    const frame = (ms: number) => {
      raf = 0;
      if (!W) return;
      const now = (ms - T0) / 1000;
      const dt = Math.min(0.05, Math.max(0, (ms - prev) / 1000));
      prev = ms;
      if (!reduced) clock += dt;
      const t = clock;
      const reveal = reduced ? 9 : now / 2.2;
      const idle = !reduced && now - lastTouch > AUTO_AFTER;
      const hasWaves = waves.length > 0 && now - waves[waves.length - 1].t < WAVE_LIFE;

      // Autopilot: a slow, unseen hand moves across the seed when nobody else does.
      let gx = pointer.x;
      let gy = pointer.y;
      let gOn = pointer.on && !idle;
      if (idle && reveal > 1) {
        const cx = (box.x0 + box.x1) / 2;
        const cy = (box.y0 + box.y1) / 2;
        gx = cx + (box.x1 - box.x0) * 0.42 * Math.sin(t * 0.23 + 1.2) * Math.cos(t * 0.09);
        gy = cy + (box.y1 - box.y0) * 0.4 * Math.sin(t * 0.17);
        gOn = true;
        addHeat(gx, gy, 3.2 * dt, T * 6);
        if (now - lastAuto > AUTO_PULSE && solid.length) {
          lastAuto = now;
          const q = solid[Math.floor(hash(Math.floor(now), 3) * solid.length)];
          pulse((q % TC) * T + T / 2, ((q / TC) | 0) * T + T / 2, now);
        }
      }

      // The frame and the block drift a little on their own.
      if (!reduced) {
        frameR.x = frameR.bx + frameR.dx + Math.sin(t * 0.21) * T * 0.6;
        frameR.y = frameR.by + frameR.dy + Math.cos(t * 0.17) * T * 0.4;
        blockR.x = blockR.bx + blockR.dx + Math.sin(t * 0.27 + 2) * T;
        blockR.y = blockR.by + blockR.dy + Math.cos(t * 0.19 + 1) * T * 1.3;
      } else {
        frameR.x = frameR.bx + frameR.dx;
        frameR.y = frameR.by + frameR.dy;
        blockR.x = blockR.bx + blockR.dx;
        blockR.y = blockR.by + blockR.dy;
      }

      // Per-tile field: drifting tone offset, heat, wave, reveal.
      const decay = Math.exp(-dt * COOL);
      let warm = false;
      for (let a = 0; a < active.length; a++) {
        const q = active[a];
        const x = (q % TC) * T + T / 2;
        const y = ((q / TC) | 0) * T + T / 2;
        const n =
          0.62 * noise(x / (T * 5.5) + t * DRIFT * 1.7, y / (T * 5.5) - t * DRIFT) +
          0.38 * noise(x / (T * 2) - t * DRIFT * 2.6, y / (T * 2) + 9.1 + t * DRIFT * 0.7);
        inside[q] = inR(blockR, x, y) ? 2 : inR(frameR, x, y) ? 1 : 0;
        // under the frame the seed drops into shadow
        off[q] = (n - 0.5) * 1.6 + 0.25 + heat[q] - (inside[q] === 1 ? 0.9 : 0);
        heat[q] *= decay;
        if (heat[q] > 0.02) warm = true;
        else heat[q] = 0;
        wv[q] = hasWaves ? Math.min(1, waveAt(x, y, now)) : 0;
        // revealed from the bottom up, each tile on its own beat
        shown[q] = reveal > (1 - y / H) * 0.75 + tHash[q] * 0.25 ? 1 : 0;
      }

      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
      ctx.clearRect(0, 0, W, H); // no ground: the print sits on the page's paper

      // fine layer: the soft silhouette
      countF.fill(0);
      for (let j = 0; j < fx.length; j++) {
        const q = fTile[j];
        if (!shown[q]) continue;
        const c = toneOf(fBand[j], fStep[j] + off[q], wv[q]);
        bucketF[c][countF[c]++] = j;
      }
      for (let c = 0; c < PALETTE.length; c++) {
        if (!countF[c]) continue;
        ctx.fillStyle = PALETTE[c];
        const b = bucketF[c];
        for (let i = 0; i < countF[c]; i++) ctx.fillRect(fx[b[i]], fy[b[i]], F, F);
      }

      // tile layer
      countT.fill(0);
      for (let s = 0; s < solid.length; s++) {
        const q = solid[s];
        if (!shown[q] || inside[q] === 2) continue;
        const c = toneOf(tBand[q], tStep[q] + off[q] + tJit[q], wv[q]);
        bucketT[c][countT[c]++] = q;
      }
      for (let c = 0; c < PALETTE.length; c++) {
        if (!countT[c]) continue;
        ctx.fillStyle = PALETTE[c];
        const b = bucketT[c];
        for (let i = 0; i < countT[c]; i++) ctx.fillRect((b[i] % TC) * T, ((b[i] / TC) | 0) * T, T, T);
      }

      const lw = Math.max(1, Math.round(dpr)) / dpr; // one device pixel line
      // letters and outlines, on every tone but the darkest
      const boxed: [number, number][] = [];
      const step = Math.floor(t * 1.3);
      const spin = Math.floor(now * 7);
      for (let c = 0; c < PALETTE.length; c++) {
        if (c % 7 === 0) continue;
        const b = bucketT[c];
        for (let i = 0; i < countT[c]; i++) {
          const q = b[i];
          if (inside[q]) continue; // the frame shows the seed bare: no letters, no outlines
          const f = tFlag[q];
          const x = (q % TC) * T;
          const y = ((q / TC) | 0) * T;
          if (f & 2) boxed.push([q % TC, (q / TC) | 0]);
          if (!atlas) continue;
          let g = -1;
          if (f & 4) g = DOT;
          else if (f & 1) {
            g = tGlyph[q];
            if (heat[q] > 0.4 || wv[q] > 0.25) g = (g + spin * 5 + ((tHash[q] * 97) | 0)) % GLYPHS.length;
            else if (f & 8) g = (g + ((step + tHash[q] * 40) | 0) * 3) % GLYPHS.length;
          }
          if (g >= 0) ctx.drawImage(atlas, g * atlasTile, 0, atlasTile, atlasTile, x, y, T, T);
        }
      }
      outlineCells(ctx, boxed, T, lw);

      // The block: the seed seen as a heat map, hot cells orange and cold ones black on violet.
      ctx.save();
      ctx.beginPath();
      ctx.rect(blockR.x, blockR.y, blockR.w, blockR.h);
      ctx.clip();
      ctx.fillStyle = BLOCK;
      ctx.fillRect(blockR.x, blockR.y, blockR.w, blockR.h);
      for (let pass = 0; pass < 2; pass++) {
        ctx.fillStyle = pass ? INK : BLOCK_HOT;
        for (let j = 0; j < fx.length; j++) {
          const q = fTile[j];
          if (inside[q] !== 2 || !shown[q]) continue;
          const e = fStep[j] + off[q];
          if (pass ? e < 0.6 : e > 2.7) ctx.fillRect(fx[j], fy[j], F, F);
        }
      }
      ctx.restore();

      // The pappus: bubbles on springs. The pointer and passing rings push them; they settle back.
      const stiff = 42;
      const damp = 7.5;
      const reach = T * 7;
      const ball = (x: number, y: number, r: number, cold: boolean) => {
        ctx.beginPath();
        ctx.arc(x, y, r, 0, Math.PI * 2);
        ctx.fillStyle = cold ? BLOCK_BUBBLE : "#FFFFFF";
        ctx.fill();
        ctx.lineWidth = Math.max(1, r * 0.13);
        ctx.strokeStyle = cold ? "#1B1140" : INK;
        ctx.stroke();
      };
      const speed = waveSpeed();
      for (const b of bubbles) {
        const q = Math.floor(b.hy / T) * TC + Math.floor(b.hx / T);
        const inBlock = inR(blockR, b.hx, b.hy);
        const want = shown[q] && (b.head || inBlock || inR(frameR, b.hx, b.hy)) ? 1 : 0;
        b.k += (want - b.k) * Math.min(1, dt * 4);
        let ax = (b.hx - b.x) * stiff - b.vx * damp;
        let ay = (b.hy - b.y) * stiff - b.vy * damp;
        if (gOn) {
          const dx = b.x - gx;
          const dy = b.y - gy;
          const d = Math.hypot(dx, dy);
          if (d < reach && d > 0.01) {
            const f = (1 - d / reach) ** 2 * reach * 26;
            ax += (dx / d) * f;
            ay += (dy / d) * f;
          }
        }
        if (hasWaves)
          for (const v of waves) {
            const age = now - v.t;
            if (age > WAVE_LIFE) continue;
            const dx = b.x - v.x;
            const dy = b.y - v.y;
            const d = Math.hypot(dx, dy) || 1;
            const o = d - age * speed;
            const f = Math.exp((-o * o) / (2 * (T * 3) ** 2)) * (1 - age / WAVE_LIFE) * T * 160;
            ax += (dx / d) * f;
            ay += (dy / d) * f;
          }
        b.vx += ax * dt;
        b.vy += ay * dt;
        b.x += b.vx * dt;
        b.y += b.vy * dt;
        if (b.k > 0.03) ball(b.x, b.y, b.r * b.k, inBlock);
      }

      // The frame: one thin Ink line.
      ctx.strokeStyle = INK;
      ctx.lineWidth = 1;
      ctx.strokeRect(frameR.x + 0.5, frameR.y + 0.5, frameR.w, frameR.h);

      while (waves.length && now - waves[0].t > WAVE_LIFE) waves.shift();
      if (visible && (!reduced || warm || hasWaves)) raf = requestAnimationFrame(frame);
    };

    const kick = () => {
      if (!raf && visible) {
        prev = performance.now();
        raf = requestAnimationFrame(frame);
      }
    };

    const local = (e: PointerEvent) => {
      const r = canvas.getBoundingClientRect();
      return { x: e.clientX - r.left, y: e.clientY - r.top };
    };
    // Drag the frame or the block; a press that barely moves is a click and sends a ring.
    let drag: { r: Rect; px: number; py: number } | null = null;
    let down: { x: number; y: number; t: number; moved: number } | null = null;
    const grabbable = (x: number, y: number) => (inR(blockR, x, y) ? blockR : inR(frameR, x, y) ? frameR : null);

    const onDown = (e: PointerEvent) => {
      const p = local(e);
      down = { x: e.clientX, y: e.clientY, t: performance.now(), moved: 0 };
      const r = grabbable(p.x, p.y);
      if (r && e.pointerType === "mouse") {
        drag = { r, px: p.x, py: p.y };
        canvas.style.cursor = "grabbing";
        canvas.setPointerCapture(e.pointerId);
      }
    };
    const onMove = (e: PointerEvent) => {
      const p = local(e);
      if (down) down.moved = Math.max(down.moved, Math.hypot(e.clientX - down.x, e.clientY - down.y));
      lastTouch = (performance.now() - T0) / 1000;
      if (drag && down && down.moved > 4) {
        drag.r.dx += p.x - drag.px;
        drag.r.dy += p.y - drag.py;
        drag.px = p.x;
        drag.py = p.y;
        pointer.x = p.x;
        pointer.y = p.y;
        kick();
        return;
      }
      if (drag) {
        drag.px = p.x;
        drag.py = p.y;
      }
      if (e.pointerType === "touch") return;
      const was = pointer.on ? { x: pointer.x, y: pointer.y } : p;
      const dist = Math.hypot(p.x - was.x, p.y - was.y);
      // lay heat along the whole stroke, not just where the event landed, so fast moves stay smooth
      const steps = Math.max(1, Math.ceil(dist / (T * 1.5)));
      const amount = (0.6 + Math.min(1.3, dist * 0.035)) / steps;
      for (let s = 1; s <= steps; s++) addHeat(was.x + ((p.x - was.x) * s) / steps, was.y + ((p.y - was.y) * s) / steps, amount, T * 5.5);
      pointer.x = p.x;
      pointer.y = p.y;
      pointer.on = true;
      if (!drag) canvas.style.cursor = grabbable(p.x, p.y) ? "grab" : "crosshair";
      const q = Math.floor(p.y / T) * TC + Math.floor(p.x / T);
      if (shown[q]) tick(1 - p.y / H, (p.x / W) * 2 - 1, dist * 0.6);
      kick();
    };
    const onLeave = () => {
      if (!drag) pointer.on = false;
    };
    const onUp = (e: PointerEvent) => {
      const p = local(e);
      const now = (performance.now() - T0) / 1000;
      lastTouch = now;
      if (down && down.moved <= 4 && performance.now() - down.t < 600) {
        pulse(p.x, p.y, now);
        drop((p.x / W) * 2 - 1);
      }
      drag = null;
      down = null;
      canvas.style.cursor = grabbable(p.x, p.y) ? "grab" : "crosshair";
      if (e.pointerType !== "mouse") pointer.on = false;
      kick();
    };
    const onCancel = () => {
      drag = null;
      down = null;
      pointer.on = false;
    };

    readTheme();
    layout();
    kick();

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
    const retheme = () => {
      readTheme();
      buildAtlas();
      kick();
    };
    document.fonts?.ready.then(retheme);
    canvas.addEventListener("pointerdown", onDown);
    canvas.addEventListener("pointermove", onMove);
    canvas.addEventListener("pointercancel", onCancel);
    canvas.addEventListener("pointerleave", onLeave);
    canvas.addEventListener("pointerup", onUp);
    const unsnap = keepSnapped(canvas, () => dpr);
    return () => {
      unsnap();
      cancelAnimationFrame(raf);
      ro.disconnect();
      io.disconnect();
      canvas.removeEventListener("pointerdown", onDown);
      canvas.removeEventListener("pointermove", onMove);
      canvas.removeEventListener("pointercancel", onCancel);
      canvas.removeEventListener("pointerleave", onLeave);
      canvas.removeEventListener("pointerup", onUp);
    };
  }, [at, size]);

  return <canvas ref={ref} aria-hidden="true" className={`block size-full cursor-crosshair touch-pan-y ${className}`} />;
}
