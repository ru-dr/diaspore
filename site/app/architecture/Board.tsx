"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { EDGES, GROUPS, NODES, TOUR, ZONES, type Edge, type Node } from "./data";

const W = 248, H = 78; // box size
const PAD = 46, HEAD = 58; // zone padding and title band
const GPAD = 26, GHEAD = 52; // group frame padding and title band
const GAP = 90; // space between groups when a layout packs them
const DOT = 28; // canvas dot spacing

const byId = Object.fromEntries(NODES.map((n) => [n.id, n]));

// One seed ramp per group, in the order a run flows: green head (what you give), amber stalk
// (the core), violet (florets, outside Diaspore), coral base (the verdict).
const RAMP: Record<string, string[]> = {
  Setup: ["#1F7A5C", "#2FAE4E", "#5FD85A", "#B8F27A"],
  "Diaspore core": ["#D9821C", "#EDB52B", "#FFD86B", "#FFF1C9"],
  "Florets and protocol": ["#3E1391", "#5A1DC7", "#8A5CE6", "#C7B1F5"],
  Results: ["#D9402A", "#F26B5E", "#FF9E8A", "#FFE9DA"],
};
const groupOf = (zone: string) => GROUPS.find((g) => g.members.includes(zone))!;
const zoneRamp = (zone: string) => RAMP[groupOf(zone).label];

type P = { x: number; y: number };
type Pos = Record<string, P>;
type Rect = { x: number; y: number; w: number; h: number };

// ───────────── Layouts ─────────────
// Inside a group, boxes keep the positions in data.ts. A layout only moves whole groups.

function zoneRects(pos: Pos): Record<string, Rect> {
  const out: Record<string, Rect> = {};
  for (const z of ZONES) {
    const ms = NODES.filter((n) => n.g === z.key).map((n) => pos[n.id]);
    const x0 = Math.min(...ms.map((p) => p.x)) - W / 2 - PAD, x1 = Math.max(...ms.map((p) => p.x)) + W / 2 + PAD;
    const y0 = Math.min(...ms.map((p) => p.y)) - H / 2 - HEAD, y1 = Math.max(...ms.map((p) => p.y)) + H / 2 + PAD;
    out[z.key] = { x: x0, y: y0, w: x1 - x0, h: y1 - y0 };
  }
  return out;
}

function groupRects(zones: Record<string, Rect>) {
  return GROUPS.map((g) => {
    const rs = g.members.map((m) => zones[m]);
    const x0 = Math.min(...rs.map((r) => r.x)) - GPAD, y0 = Math.min(...rs.map((r) => r.y)) - GHEAD;
    const x1 = Math.max(...rs.map((r) => r.x + r.w)) + GPAD, y1 = Math.max(...rs.map((r) => r.y + r.h)) + GPAD;
    return { ...g, x: x0, y: y0, w: x1 - x0, h: y1 - y0 };
  });
}

function boundsOf(rs: Rect[]): Rect {
  const x0 = Math.min(...rs.map((r) => r.x)), y0 = Math.min(...rs.map((r) => r.y));
  const x1 = Math.max(...rs.map((r) => r.x + r.w)), y1 = Math.max(...rs.map((r) => r.y + r.h));
  return { x: x0, y: y0, w: x1 - x0, h: y1 - y0 };
}

const BASE: Pos = Object.fromEntries(NODES.map((n) => [n.id, { x: n.x, y: n.y }]));
const BASE_GROUPS = groupRects(zoneRects(BASE));

// Rows of group names, in run order. Each row is laid left to right, rows top to bottom.
const ARRANGE: Record<string, string[][]> = {
  flow: [["Setup", "Diaspore core", "Florets and protocol", "Results"]],
  grid: [["Setup", "Diaspore core"], ["Results", "Florets and protocol"]],
  stack: [["Setup"], ["Diaspore core"], ["Florets and protocol"], ["Results"]],
};

function arrange(kind: string): Pos {
  if (kind === "map") return BASE;
  const shift: Record<string, P> = {};
  let y = 0;
  for (const row of ARRANGE[kind]) {
    const rs = row.map((l) => BASE_GROUPS.find((g) => g.label === l)!);
    const rowH = Math.max(...rs.map((r) => r.h));
    const rowW = rs.reduce((s, r) => s + r.w, 0) + GAP * (rs.length - 1);
    let x = -rowW / 2; // centre each row
    for (const r of rs) {
      shift[r.label] = { x: x - r.x, y: y - r.y };
      x += r.w + GAP;
    }
    y += rowH + GAP;
  }
  return Object.fromEntries(NODES.map((n) => {
    const s = shift[groupOf(n.g).label];
    return [n.id, { x: n.x + s.x, y: n.y + s.y }];
  }));
}

const LAYOUTS = ["map", "flow", "grid", "stack"] as const;
type Layout = (typeof LAYOUTS)[number];
const LAYOUT_LABEL: Record<Layout | "auto", string> = { auto: "Auto", map: "Map", flow: "Flow", grid: "Grid", stack: "Stack" };

// Auto: the layout whose shape is closest to the screen's.
function pickAuto(aspect: number): Layout {
  let best: Layout = "map", diff = Infinity;
  for (const l of LAYOUTS) {
    const b = boundsOf(groupRects(zoneRects(arrange(l))));
    const d = Math.abs(Math.log(b.w / b.h / aspect));
    if (d < diff) { diff = d; best = l; }
  }
  return best;
}

// ───────────── Geometry ─────────────

function exitPoint(c: P, tx: number, ty: number) {
  const dx = tx - c.x, dy = ty - c.y;
  if (dx === 0 && dy === 0) return c;
  const s = Math.min((W / 2 + 6) / Math.abs(dx || 1e-9), (H / 2 + 6) / Math.abs(dy || 1e-9));
  return { x: c.x + dx * s, y: c.y + dy * s };
}

function edgeGeometry(e: Edge, pos: Pos) {
  const a = pos[e.from], b = pos[e.to];
  const mx = (a.x + b.x) / 2, my = (a.y + b.y) / 2;
  const len = Math.hypot(b.x - a.x, b.y - a.y) || 1;
  const cx = mx + (-(b.y - a.y) / len) * e.bend, cy = my + ((b.x - a.x) / len) * e.bend;
  const p = exitPoint(a, cx, cy), q = exitPoint(b, cx, cy);
  const d = e.bend ? `M${p.x},${p.y} Q${cx},${cy} ${q.x},${q.y}` : `M${p.x},${p.y} L${q.x},${q.y}`;
  const lx = e.bend ? 0.25 * p.x + 0.5 * cx + 0.25 * q.x : (p.x + q.x) / 2;
  const ly = e.bend ? 0.25 * p.y + 0.5 * cy + 0.25 * q.y : (p.y + q.y) / 2;
  const at = (t: number) => e.bend
    ? { x: (1 - t) * (1 - t) * p.x + 2 * (1 - t) * t * cx + t * t * q.x, y: (1 - t) * (1 - t) * p.y + 2 * (1 - t) * t * cy + t * t * q.y }
    : { x: p.x + (q.x - p.x) * t, y: p.y + (q.y - p.y) * t };
  return { d, lx, ly, at, len: Math.hypot(q.x - p.x, q.y - p.y), vertical: Math.abs(q.y - p.y) > Math.abs(q.x - p.x) };
}

// Link labels are tags: one line when the link has room for the tag plus some line and the
// arrowhead on both sides, else two lines split at the space nearest the middle.
const LFONT = 14, CH = LFONT * 0.6, LLINE = 18;
function tagLines(label: string, room: number): string[] {
  if (label.length * CH + 20 <= room || !label.includes(" ")) return [label];
  const mid = label.length / 2;
  let best = -1;
  for (let i = 0; i < label.length; i++) if (label[i] === " " && (best < 0 || Math.abs(i - mid) < Math.abs(best - mid))) best = i;
  return [label.slice(0, best), label.slice(best + 1)];
}

function tagSize(label: string, room: number) {
  const lines = tagLines(label, room);
  return { lines, w: Math.max(...lines.map((l) => l.length)) * CH + 16, h: lines.length * LLINE + 8 };
}

type Placed = { e: Edge; x: number; y: number; lines: string[]; w: number; h: number };

// Place each tag at the first spot along its link that overlaps no placed tag and no box:
// the middle first, then further out on either side. Lit links go first so they get the middle.
function placeTags(edges: Edge[], pos: Pos, lit: (e: Edge) => boolean): Placed[] {
  const hit = (a: { x: number; y: number; w: number; h: number }, b: { x: number; y: number; w: number; h: number }, m: number) =>
    Math.abs(a.x - b.x) * 2 < a.w + b.w + m && Math.abs(a.y - b.y) * 2 < a.h + b.h + m;
  const boxes = NODES.map((n) => ({ x: pos[n.id].x, y: pos[n.id].y, w: W, h: H }));
  const out: Placed[] = [];
  const order = [...edges].sort((a, b) => Number(lit(b)) - Number(lit(a)));
  for (const e of order) {
    const g = edgeGeometry(e, pos);
    const { lines, w, h } = tagSize(e.label, g.vertical ? Infinity : g.len - 70);
    let best: Placed | null = null;
    for (const t of [0.5, 0.4, 0.6, 0.32, 0.68, 0.25, 0.75, 0.18, 0.82]) {
      const c = g.at(t);
      const r = { x: c.x, y: c.y, w, h };
      if (!out.some((o) => hit(o, r, 8)) && !boxes.some((b) => hit(b, r, 4))) { best = { e, x: c.x, y: c.y, lines, w, h }; break; }
    }
    out.push(best ?? { e, x: g.lx, y: g.ly, lines, w, h });
  }
  return out;
}

function Tag({ x, y, lines, w, h, on }: { x: number; y: number; lines: string[]; w: number; h: number; on: boolean }) {
  return (
    <g>
      <rect x={x - w / 2} y={y - h / 2} width={w} height={h} fill="var(--c-card)" stroke={on ? "var(--c-ink)" : "var(--c-line)"} strokeWidth={on ? 1.5 : 1} />
      <text x={x} y={y - ((lines.length - 1) * LLINE) / 2} textAnchor="middle" dominantBaseline="central"
        className={`font-mono ${on ? "fill-ink" : "fill-muted"}`} fontSize={LFONT} fontWeight={on ? 600 : 500}>
        {lines.map((l, i) => <tspan key={i} x={x} dy={i === 0 ? 0 : LLINE}>{l}</tspan>)}
      </text>
    </g>
  );
}

// Box text fits the box: a long subtitle wraps at the space nearest the middle, and any line
// still too wide is set smaller. Widths are estimates from the font's average glyph width.
const INNER = W - H / 6 - 28; // box width less the cell strip and padding
function split(t: string): string[] {
  const mid = t.length / 2;
  let best = -1;
  for (let i = 0; i < t.length; i++) if (t[i] === " " && (best < 0 || Math.abs(i - mid) < Math.abs(best - mid))) best = i;
  return best < 0 ? [t] : [t.slice(0, best).replace(/ ·$/, ""), t.slice(best + 1)];
}
const fit = (t: string, size: number, glyph: number) => Math.min(size, INNER / (t.length * glyph));

function BoxText({ x, y, label, sub }: { x: number; y: number; label: string; sub: string }) {
  const subs = sub.length * 14 * 0.52 > INNER ? split(sub) : [sub];
  const two = subs.length > 1;
  const ls = fit(label, 19, 0.56);
  const ss = Math.min(...subs.map((l) => fit(l, 14, 0.52)));
  return (
    <>
      <text x={x} y={y - (two ? 15 : 8)} textAnchor="middle" className="fill-ink font-sans" fontSize={ls} fontWeight={600}>{label}</text>
      <text x={x} y={y + (two ? 9 : 18)} textAnchor="middle" className="fill-muted font-sans" fontSize={ss}>
        {subs.map((l, i) => <tspan key={i} x={x} dy={i === 0 ? 0 : 17}>{l}</tspan>)}
      </text>
    </>
  );
}

const ease = (t: number) => (t >= 1 ? 1 : 1 - Math.pow(2, -10 * t)); // ease-out-expo
const STEP_MS = 6000; // trace autoplay: time on each step
const FOCUS_W = 1300, FOCUS_H = 800; // trace: the board area kept in view around a step's box

// A small block of mosaic cells: fixed pseudo-random shades from a ramp.
function cells(seed: string, n: number) {
  let h = 2166136261;
  for (const c of seed) h = Math.imul(h ^ c.charCodeAt(0), 16777619);
  return Array.from({ length: n }, (_, i) => {
    h = Math.imul(h ^ (i + 1), 2654435761);
    return (h >>> 0) % 4;
  });
}

function Cells({ x, y, size, cols, rows, ramp, seed }: { x: number; y: number; size: number; cols: number; rows: number; ramp: string[]; seed: string }) {
  return (
    <g shapeRendering="crispEdges">
      {cells(seed, cols * rows).map((s, i) => (
        <rect key={i} x={x + (i % cols) * size} y={y + Math.floor(i / cols) * size} width={size + 0.5} height={size + 0.5} fill={ramp[s]} />
      ))}
    </g>
  );
}

const shadow = "shadow-[0_1px_2px_rgb(0_0_0/.06),0_8px_24px_-12px_rgb(0_0_0/.18)]";

// ───────────── Board ─────────────

export function Board({ logo, logoDark }: { logo: string; logoDark: string }) {
  const [choice, setChoice] = useState<Layout | "auto">("auto");
  const [layout, setLayout] = useState<Layout>("map");
  const [pos, setPos] = useState<Pos>(BASE);
  const [view, setView] = useState({ x: 0, y: 0, k: 0.4 });
  const [sel, setSel] = useState<string | null>(null);
  const [step, setStep] = useState<number | null>(null); // trace a run
  const [playing, setPlaying] = useState(false);
  const [allLinks, setAllLinks] = useState(false);
  const [dark, setDark] = useState(false);
  const [hint, setHint] = useState(true);
  const svgRef = useRef<SVGSVGElement>(null);
  const posRef = useRef(pos), viewRef = useRef(view), anim = useRef(0);
  const drag = useRef<{ x: number; y: number; vx: number; vy: number; moved: boolean } | null>(null);
  posRef.current = pos;
  viewRef.current = view;

  const zones = useMemo(() => zoneRects(pos), [pos]);
  const groups = useMemo(() => groupRects(zones), [zones]);

  useEffect(() => {
    const saved = localStorage.getItem("atlas-theme");
    setDark(saved ? saved === "dark" : matchMedia("(prefers-color-scheme: dark)").matches);
    const t = setTimeout(() => setHint(false), 5000);
    return () => clearTimeout(t);
  }, []);

  const tourNode = step !== null ? TOUR[step] : null;
  const panel = step === null && sel ? byId[sel] : null;

  // The view that fits a board into the screen, clear of the header and any open panel.
  const fitView = useCallback((b: Rect) => {
    const el = svgRef.current;
    if (!el) return viewRef.current;
    const { width, height } = el.getBoundingClientRect();
    const right = panel && width > 900 ? 560 : 0;
    const bottom = step !== null ? 170 : 0;
    const top = 84, pad = 28;
    const aw = width - right - 2 * pad, ah = height - top - bottom - 2 * pad;
    const k = Math.min(aw / b.w, ah / b.h);
    return { k, x: pad + (aw - b.w * k) / 2 - b.x * k, y: top + pad + (ah - b.h * k) / 2 - b.y * k };
  }, [panel, step]);

  // Move boxes and view together to a layout, animated.
  const go = useCallback((target: Layout, animate = true) => {
    const to = arrange(target);
    const toView = fitView(boundsOf(groupRects(zoneRects(to))));
    const from = posRef.current, fromView = viewRef.current;
    cancelAnimationFrame(anim.current);
    setLayout(target);
    const reduce = matchMedia("(prefers-reduced-motion: reduce)").matches;
    if (!animate || reduce) { setPos(to); setView(toView); return; }
    const t0 = performance.now();
    const tick = (now: number) => {
      const t = ease((now - t0) / 700);
      setPos(Object.fromEntries(NODES.map((n) => {
        const a = from[n.id], b = to[n.id];
        return [n.id, { x: a.x + (b.x - a.x) * t, y: a.y + (b.y - a.y) * t }];
      })));
      setView({ k: fromView.k + (toView.k - fromView.k) * t, x: fromView.x + (toView.x - fromView.x) * t, y: fromView.y + (toView.y - fromView.y) * t });
      if (t < 1) anim.current = requestAnimationFrame(tick);
    };
    anim.current = requestAnimationFrame(tick);
  }, [fitView]);

  const resolve = useCallback(() => {
    const el = svgRef.current;
    if (!el) return layout;
    const { width, height } = el.getBoundingClientRect();
    return choice === "auto" ? pickAuto((width - (panel && width > 900 ? 560 : 0)) / Math.max(1, height - 84)) : choice;
  }, [choice, layout, panel]);

  // Re-fit when the layout choice, the panel or the screen changes.
  const first = useRef(true);
  useEffect(() => {
    go(resolve(), !first.current);
    first.current = false;
    const onResize = () => go(resolve(), false);
    addEventListener("resize", onResize);
    return () => removeEventListener("resize", onResize);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [choice, panel === null, step === null]);

  // Wheel zoom around the pointer.
  useEffect(() => {
    const el = svgRef.current;
    if (!el) return;
    const onWheel = (ev: WheelEvent) => {
      ev.preventDefault();
      cancelAnimationFrame(anim.current);
      const r = el.getBoundingClientRect();
      const px = ev.clientX - r.left, py = ev.clientY - r.top;
      setView((v) => {
        const k = Math.min(2.5, Math.max(0.12, v.k * Math.exp(-ev.deltaY * 0.0015)));
        return { k, x: px - ((px - v.x) * k) / v.k, y: py - ((py - v.y) * k) / v.k };
      });
    };
    el.addEventListener("wheel", onWheel, { passive: false });
    return () => el.removeEventListener("wheel", onWheel);
  }, []);

  // Keys: Esc closes, arrows step through a trace.
  useEffect(() => {
    const onKey = (ev: KeyboardEvent) => {
      if (ev.key === "Escape") { setSel(null); setStep(null); setPlaying(false); }
      if (step === null) return;
      if (ev.key === "ArrowRight") setStep((s) => Math.min(TOUR.length - 1, (s ?? 0) + 1));
      if (ev.key === "ArrowLeft") setStep((s) => Math.max(0, (s ?? 0) - 1));
    };
    addEventListener("keydown", onKey);
    return () => removeEventListener("keydown", onKey);
  }, [step]);

  // Autoplay: one step every STEP_MS, stopping at the end.
  useEffect(() => {
    if (!playing || step === null) return;
    if (step >= TOUR.length - 1) { setPlaying(false); return; }
    const t = setTimeout(() => setStep((s) => (s ?? 0) + 1), STEP_MS);
    return () => clearTimeout(t);
  }, [playing, step]);

  // Trace: glide to the step's box, close enough to read it, with its neighbours still in view.
  useEffect(() => {
    if (step === null) return;
    const p = posRef.current[TOUR[step].id];
    if (!p) return;
    const toView = fitView({ x: p.x - FOCUS_W / 2, y: p.y - FOCUS_H / 2, w: FOCUS_W, h: FOCUS_H });
    const fromView = viewRef.current;
    cancelAnimationFrame(anim.current);
    if (matchMedia("(prefers-reduced-motion: reduce)").matches) { setView(toView); return; }
    const t0 = performance.now();
    const tick = (now: number) => {
      const t = ease((now - t0) / 700);
      setView({ k: fromView.k + (toView.k - fromView.k) * t, x: fromView.x + (toView.x - fromView.x) * t, y: fromView.y + (toView.y - fromView.y) * t });
      if (t < 1) anim.current = requestAnimationFrame(tick);
    };
    anim.current = requestAnimationFrame(tick);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [step]);

  // What is lit: the trace step's box and links, or the selected box and its links.
  const seen = useMemo(() => {
    if (!tourNode) return null;
    return new Set(TOUR.slice(0, (step ?? 0) + 1).map((t) => t.id));
  }, [tourNode, step]);
  const via = (e: Edge) => !!tourNode && tourNode.via.some(([a, b]) => a === e.from && b === e.to);
  const linked = (e: Edge) => (tourNode ? via(e) : sel !== null && (e.from === sel || e.to === sel));
  const focus = tourNode?.id ?? sel;
  const shown = EDGES.filter((e) => e.main || allLinks || linked(e));
  const dim = focus !== null;

  return (
    <div className={`fixed inset-0 overflow-hidden bg-paper text-ink ${dark ? "atlas-dark" : ""}`} data-lenis-prevent>
      <svg
        ref={svgRef}
        className="absolute inset-0 h-full w-full cursor-grab touch-none select-none active:cursor-grabbing"
        role="img"
        aria-label="Diaspore architecture diagram"
        onPointerDown={(ev) => {
          cancelAnimationFrame(anim.current);
          drag.current = { x: ev.clientX, y: ev.clientY, vx: view.x, vy: view.y, moved: false };
          (ev.target as Element).setPointerCapture?.(ev.pointerId);
        }}
        onPointerMove={(ev) => {
          const d = drag.current;
          if (!d) return;
          const dx = ev.clientX - d.x, dy = ev.clientY - d.y;
          if (Math.abs(dx) + Math.abs(dy) > 3) d.moved = true;
          if (d.moved) setView((v) => ({ ...v, x: d.vx + dx, y: d.vy + dy }));
        }}
        onPointerUp={(ev) => {
          const d = drag.current;
          drag.current = null;
          if (d && !d.moved) {
            const id = (ev.target as Element).closest?.("[data-node]")?.getAttribute("data-node") ?? null;
            if (step !== null) {
              const i = TOUR.findIndex((t) => t.id === id);
              if (i >= 0) setStep(i);
            } else setSel(id);
          }
        }}
      >
        <defs>
          {/* the canvas: square dots that pan and zoom with the board */}
          <pattern id="dots" width={DOT} height={DOT} patternUnits="userSpaceOnUse"
            patternTransform={`translate(${view.x},${view.y}) scale(${view.k})`}>
            <rect x={0} y={0} width={2.4} height={2.4} fill="var(--c-faint)" opacity={0.45} />
          </pattern>
          <marker id="arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse">
            <path d="M0,0 L10,5 L0,10 z" fill="var(--c-faint)" />
          </marker>
          <marker id="arrow-on" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse">
            <path d="M0,0 L10,5 L0,10 z" fill="var(--c-ink)" />
          </marker>
        </defs>
        <rect width="100%" height="100%" fill="url(#dots)" />
        <g transform={`translate(${view.x},${view.y}) scale(${view.k})`}>
          {groups.map((g) => (
            <g key={g.label}>
              <rect x={g.x} y={g.y} width={g.w} height={g.h} fill="none" stroke={RAMP[g.label][1]} strokeOpacity={0.6} strokeWidth={2} strokeDasharray="10 8" />
              <rect x={g.x + 14} y={g.y + 12} width={300 + g.note.length * 8.6} height={30} fill="var(--c-paper)" />
              <Cells x={g.x + 22} y={g.y + 16} size={11} cols={2} rows={2} ramp={RAMP[g.label]} seed={g.label} />
              <text x={g.x + 58} y={g.y + 34} className="fill-ink font-sans" fontSize={24} fontWeight={600}>
                {g.label}
                <tspan className="fill-muted" fontWeight={400} fontSize={18} dx={14}>{g.note}</tspan>
              </text>
            </g>
          ))}
          {ZONES.map((z) => {
            const r = zones[z.key];
            return (
              <g key={z.key}>
                <rect x={r.x} y={r.y} width={r.w} height={r.h} fill="var(--c-paper)" stroke="var(--c-line)" strokeWidth={1.5} />
                <rect x={r.x} y={r.y} width={r.w} height={r.h} fill={zoneRamp(z.key)[2]} fillOpacity={dark ? 0.06 : 0.09} />
                <rect x={r.x + 20} y={r.y + 22} width={10} height={10} fill={zoneRamp(z.key)[1]} />
                <text x={r.x + 40} y={r.y + 32} className="fill-muted font-mono uppercase" fontSize={15} letterSpacing="0.08em">{z.label}</text>
              </g>
            );
          })}
          {shown.map((e) => {
            const { d } = edgeGeometry(e, pos);
            const on = linked(e);
            return (
              <path key={`${e.from}-${e.to}`} d={d} fill="none"
                stroke={on ? (tourNode ? zoneRamp(byId[e.to].g)[0] : "var(--c-ink)") : "var(--c-faint)"}
                strokeWidth={on ? 3 : 1.5} strokeDasharray={e.dashed ? "6 6" : undefined}
                markerEnd={`url(#${on ? "arrow-on" : "arrow"})`} markerStart={e.both ? `url(#${on ? "arrow-on" : "arrow"})` : undefined}
                opacity={dim && !on ? 0.25 : 1} />
            );
          })}
          {placeTags(shown, pos, linked).map((t) => {
            const on = linked(t.e);
            return (
              <g key={`l-${t.e.from}-${t.e.to}`} opacity={dim && !on ? 0.25 : 1}>
                <Tag x={t.x} y={t.y} lines={t.lines} w={t.w} h={t.h} on={on} />
              </g>
            );
          })}
          {NODES.map((n) => {
            const p = pos[n.id];
            const on = n.id === focus;
            const faded = dim && !on && !(seen?.has(n.id) ?? false) && !(sel && !tourNode && EDGES.some((e) => linked(e) && (e.from === n.id || e.to === n.id)));
            return (
              <g key={n.id} data-node={n.id} className="cursor-pointer" tabIndex={0} role="button" aria-label={n.label}
                opacity={faded ? 0.35 : 1}
                onKeyDown={(ev) => (ev.key === "Enter" || ev.key === " ") && setSel(n.id)}>
                <rect x={p.x - W / 2} y={p.y - H / 2} width={W} height={H} fill="var(--c-card)"
                  stroke={on ? zoneRamp(n.g)[0] : "var(--c-line)"} strokeWidth={on ? 3 : 1.5} />
                <Cells x={p.x - W / 2} y={p.y - H / 2} size={H / 6} cols={1} rows={6} ramp={zoneRamp(n.g)} seed={n.id} />
                <BoxText x={p.x + H / 12} y={p.y} label={n.label} sub={n.sub} />
                {tourNode && seen?.has(n.id) && (
                  <text x={p.x + W / 2 - 10} y={p.y - H / 2 + 18} textAnchor="end" className="fill-muted font-mono" fontSize={12}>
                    {TOUR.findIndex((t) => t.id === n.id) + 1}
                  </text>
                )}
              </g>
            );
          })}
        </g>
      </svg>

      <header className="pointer-events-none absolute inset-x-0 top-0 flex flex-wrap items-start gap-2 p-3">
        <a href={`${process.env.NEXT_PUBLIC_BASE_PATH ?? ""}/`} aria-label="Diaspore home" className={`pointer-events-auto flex shrink-0 items-center gap-3 border border-line bg-card py-1.5 pl-2 pr-4 ${shadow}`}>
          <span className="block leading-none text-ink [&_svg]:h-10 [&_svg]:w-auto" dangerouslySetInnerHTML={{ __html: dark ? logoDark : logo }} />
          <span className="h-6 w-px bg-line" />
          <span className="text-[15px] text-muted">Architecture</span>
        </a>
        <div className={`pointer-events-auto ml-auto flex max-w-full items-center gap-0.5 overflow-x-auto whitespace-nowrap border border-line bg-card p-1 text-[13.5px] font-medium [scrollbar-width:none] ${shadow}`}>
          <button
            className={`h-9 shrink-0 px-3 ${step !== null ? "bg-ink text-paper" : "hover:bg-paper"}`}
            onClick={() => { if (step === null) { setSel(null); setStep(0); setPlaying(true); } else { setStep(null); setPlaying(false); } }}
            aria-pressed={step !== null}
          >
            {step !== null ? "■ Stop trace" : "▶ Trace a run"}
          </button>
          <span className="mx-0.5 h-5 w-px shrink-0 bg-line" />
          <div className="flex shrink-0" role="group" aria-label="Layout">
            {(["auto", ...LAYOUTS] as const).map((l) => (
              <button key={l} onClick={() => setChoice(l)} aria-pressed={choice === l}
                className={`h-9 shrink-0 px-2 ${choice === l ? "bg-ink text-paper" : "hover:bg-paper"}`}
                title={l === "auto" ? `Fits the screen (now ${LAYOUT_LABEL[layout]})` : undefined}>
                {LAYOUT_LABEL[l]}
              </button>
            ))}
          </div>
          <span className="mx-0.5 h-5 w-px shrink-0 bg-line" />
          <button className="h-9 shrink-0 px-2 hover:bg-paper" onClick={() => setView((v) => ({ ...v, k: Math.max(0.12, v.k / 1.25) }))} aria-label="Zoom out">−</button>
          <span className="min-w-11 text-center font-mono text-[12px] text-muted tabular-nums">{Math.round(view.k * 100)}%</span>
          <button className="h-9 shrink-0 px-2 hover:bg-paper" onClick={() => setView((v) => ({ ...v, k: Math.min(2.5, v.k * 1.25) }))} aria-label="Zoom in">+</button>
          <button className="h-9 shrink-0 px-2 hover:bg-paper" onClick={() => go(layout)}>Fit</button>
          <span className="mx-0.5 h-5 w-px shrink-0 bg-line" />
          <button className={`h-9 shrink-0 px-2 ${allLinks ? "bg-ink text-paper" : "hover:bg-paper"}`} onClick={() => setAllLinks((a) => !a)} aria-pressed={allLinks}>All links</button>
          <button className="h-9 shrink-0 px-2 hover:bg-paper" onClick={() => setDark((d) => { localStorage.setItem("atlas-theme", d ? "light" : "dark"); return !d; })}
            aria-label={dark ? "Switch to light mode" : "Switch to dark mode"}>
            {dark ? "☀" : "☾"}
          </button>
        </div>
      </header>

      {step === null && !panel && (
        <p className={`pointer-events-none absolute bottom-4 left-1/2 -translate-x-1/2 border border-line bg-card px-4 py-2 text-[14px] text-muted transition-opacity duration-700 ease-out-expo ${hint ? "opacity-100" : "opacity-0"}`}>
          Click a box to see what it takes, what it gives, and its code. Drag to move, scroll to zoom.
        </p>
      )}

      {tourNode && step !== null && (
        <TraceCard
          step={step}
          playing={playing}
          onStep={(i) => { setPlaying(false); setStep(Math.max(0, Math.min(TOUR.length - 1, i))); }}
          onPlay={() => { if (step >= TOUR.length - 1) setStep(0); setPlaying((p) => !p); }}
          onOpen={() => { const id = tourNode.id; setStep(null); setPlaying(false); setSel(id); }}
          onClose={() => { setStep(null); setPlaying(false); }}
        />
      )}

      {panel && <Drawer node={panel} onClose={() => setSel(null)} onPick={setSel} />}
    </div>
  );
}

function TraceCard({ step, playing, onStep, onPlay, onOpen, onClose }: {
  step: number; playing: boolean; onStep: (i: number) => void; onPlay: () => void; onOpen: () => void; onClose: () => void;
}) {
  const t = TOUR[step];
  const n = byId[t.id];
  return (
    <div className={`absolute inset-x-2 bottom-2 mx-auto max-w-[760px] overflow-hidden border border-line bg-card p-4 sm:bottom-4 sm:p-5 ${shadow}`} role="region" aria-label="Trace a run" aria-live="polite">
      {playing && step < TOUR.length - 1 && (
        <div key={step} className="absolute inset-x-0 top-0 h-[3px] origin-left bg-ink" style={{ animation: `countdown ${STEP_MS}ms linear forwards` }} aria-hidden />
      )}
      <div className="flex items-center gap-3">
        <svg width="22" height="22" aria-hidden><Cells x={0} y={0} size={11} cols={2} rows={2} ramp={zoneRamp(n.g)} seed={n.id} /></svg>
        <p className="font-display text-[19px] font-semibold tracking-[-0.02em]">{n.label}</p>
        <p className="ml-auto font-mono text-[12px] text-muted tabular-nums">{step + 1} / {TOUR.length}</p>
        <button onClick={onClose} className="grid h-8 w-8 place-items-center text-muted hover:bg-paper hover:text-ink" aria-label="Stop trace">✕</button>
      </div>
      <p className="mt-2 min-h-[4.5em] text-[15px] leading-relaxed">{t.text}</p>
      <div className="mt-3 h-[3px] bg-line">
        <div className="h-full bg-ink transition-[width] duration-500 ease-out-expo" style={{ width: `${((step + 1) / TOUR.length) * 100}%` }} />
      </div>
      <div className="mt-3 flex flex-wrap items-center gap-2 text-[14px] font-medium">
        <button onClick={() => onStep(step - 1)} disabled={step === 0} className="h-9 border border-line px-3.5 hover:border-ink disabled:opacity-40">← Back</button>
        <button onClick={onPlay} className="h-9 min-w-[92px] bg-ink px-3.5 text-paper hover:bg-ink/85">{playing ? "Pause" : step >= TOUR.length - 1 ? "Restart" : "Play"}</button>
        <button onClick={() => onStep(step + 1)} disabled={step >= TOUR.length - 1} className="h-9 border border-line px-3.5 hover:border-ink disabled:opacity-40">Next →</button>
        <button onClick={onOpen} className="ml-auto h-9 px-3 text-muted underline decoration-line underline-offset-4 hover:text-ink hover:decoration-ink">Open {n.label}</button>
      </div>
    </div>
  );
}

function Drawer({ node, onClose, onPick }: { node: Node; onClose: () => void; onPick: (id: string) => void }) {
  const ins = EDGES.filter((e) => e.to === node.id);
  const outs = EDGES.filter((e) => e.from === node.id);
  return (
    <aside className={`absolute inset-x-2 bottom-2 top-auto h-[70vh] overflow-y-auto border border-line bg-card p-6 md:inset-x-auto md:bottom-3 md:right-3 md:top-[76px] md:h-auto md:w-[540px] ${shadow}`}>
      <div className="flex items-start justify-between gap-4">
        <div>
          <svg width="44" height="22" className="mb-3" aria-hidden><Cells x={0} y={0} size={11} cols={4} rows={2} ramp={zoneRamp(node.g)} seed={node.id} /></svg>
          <p className="font-mono text-[12px] uppercase tracking-[0.08em] text-muted">{ZONES.find((z) => z.key === node.g)?.label}</p>
          <h2 className="mt-1 font-display text-[30px] font-semibold leading-tight tracking-[-0.03em]">{node.label}</h2>
          <p className="mt-1 font-mono text-[13px] text-muted">{node.file}</p>
        </div>
        <button onClick={onClose} className="grid h-8 w-8 place-items-center text-muted hover:bg-paper hover:text-ink" aria-label="Close">✕</button>
      </div>
      <p className="mt-4 text-[15.5px] leading-relaxed">{node.what}</p>

      <div className="mt-5 grid gap-3 sm:grid-cols-2">
        <IO title="Takes" rows={node.takes} />
        <IO title="Gives" rows={node.gives} />
      </div>

      <Section title="How it works">
        <ol className="list-decimal space-y-1.5 pl-5 text-[14.5px] leading-relaxed">
          {node.steps.map((s, i) => <li key={i}>{s}</li>)}
        </ol>
      </Section>

      {node.uses.length > 0 && (
        <Section title="Uses">
          <ul className="flex flex-wrap gap-1.5">
            {node.uses.map((u) => <li key={u} className="border border-line bg-paper px-2 py-1 font-mono text-[12.5px]">{u}</li>)}
          </ul>
        </Section>
      )}

      {(ins.length > 0 || outs.length > 0) && (
        <Section title="Connections">
          <ul className="space-y-1 text-[14px]">
            {ins.map((e) => (
              <li key={`i-${e.from}`}>
                <button className="underline decoration-line underline-offset-4 hover:decoration-ink" onClick={() => onPick(e.from)}>{byId[e.from].label}</button>
                <span className="text-muted"> → here: {e.label}</span>
              </li>
            ))}
            {outs.map((e) => (
              <li key={`o-${e.to}`}>
                <span className="text-muted">here → </span>
                <button className="underline decoration-line underline-offset-4 hover:decoration-ink" onClick={() => onPick(e.to)}>{byId[e.to].label}</button>
                <span className="text-muted">: {e.label}</span>
              </li>
            ))}
          </ul>
        </Section>
      )}

      {node.code && (
        <Section title={node.code.title}>
          <Pre>{node.code.src}</Pre>
        </Section>
      )}

      {node.example && (
        <Section title="Example">
          <p className="mb-1 font-mono text-[11.5px] uppercase tracking-[0.08em] text-muted">In</p>
          <Pre>{node.example.in}</Pre>
          <p className="mb-1 mt-3 font-mono text-[11.5px] uppercase tracking-[0.08em] text-muted">Out</p>
          <Pre>{node.example.out}</Pre>
        </Section>
      )}
    </aside>
  );
}

function IO({ title, rows }: { title: string; rows: [string, string][] }) {
  return (
    <div className="bg-paper p-3.5">
      <p className="font-mono text-[11.5px] uppercase tracking-[0.08em] text-muted">{title}</p>
      <dl className="mt-2 space-y-2">
        {rows.map(([k, v]) => (
          <div key={k}>
            <dt className="font-mono text-[13px] font-medium">{k}</dt>
            <dd className="text-[13.5px] leading-snug text-muted">{v}</dd>
          </div>
        ))}
      </dl>
    </div>
  );
}

function Section({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <section className="mt-6">
      <h3 className="mb-2 font-mono text-[12px] uppercase tracking-[0.08em] text-muted">{title}</h3>
      {children}
    </section>
  );
}

function Pre({ children }: { children: string }) {
  return <pre className="overflow-x-auto border border-line bg-paper p-3.5 font-mono text-[12.5px] leading-relaxed text-ink">{children}</pre>;
}
