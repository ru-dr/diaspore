"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { EDGES, GROUPS, NODES, ZONES, type Edge, type Node } from "./data";

const W = 248, H = 78; // box size
const PAD = 46, HEAD = 58; // zone padding and title band
const GPAD = 26, GHEAD = 52; // group frame padding and title band

const byId = Object.fromEntries(NODES.map((n) => [n.id, n]));

// One seed ramp per group, in the order a run flows: green head (what you give), amber stalk
// (the core), violet (florets, outside Diaspore), coral base (the verdict).
const RAMP: Record<string, string[]> = {
  Setup: ["#1F7A5C", "#2FAE4E", "#5FD85A", "#B8F27A"],
  "Diaspore core": ["#D9821C", "#EDB52B", "#FFD86B", "#FFF1C9"],
  "Florets and protocol": ["#3E1391", "#5A1DC7", "#8A5CE6", "#C7B1F5"],
  Results: ["#D9402A", "#F26B5E", "#FF9E8A", "#FFE9DA"],
};
const zoneRamp = (key: string) => RAMP[GROUPS.find((g) => g.members.includes(key))!.label];

// A small block of mosaic cells: fixed pseudo-random shades from a ramp, so it never changes.
function cells(seed: string, n: number) {
  let h = 2166136261;
  for (const c of seed) h = Math.imul(h ^ c.charCodeAt(0), 16777619);
  return Array.from({ length: n }, (_, i) => {
    h = Math.imul(h ^ (i + 1), 2654435761);
    return (h >>> 0) % 4;
  });
}

function Cells({ x, y, size, cols, rows, ramp, seed }: { x: number; y: number; size: number; cols: number; rows: number; ramp: string[]; seed: string }) {
  const c = cells(seed, cols * rows);
  return (
    <g shapeRendering="crispEdges">
      {c.map((s, i) => (
        <rect key={i} x={x + (i % cols) * size} y={y + Math.floor(i / cols) * size} width={size + 0.5} height={size + 0.5} fill={ramp[s]} />
      ))}
    </g>
  );
}

type Rect = { x: number; y: number; w: number; h: number };

function zoneRects(): Record<string, Rect> {
  const out: Record<string, Rect> = {};
  for (const z of ZONES) {
    const ms = NODES.filter((n) => n.g === z.key);
    const x0 = Math.min(...ms.map((n) => n.x)) - W / 2 - PAD;
    const x1 = Math.max(...ms.map((n) => n.x)) + W / 2 + PAD;
    const y0 = Math.min(...ms.map((n) => n.y)) - H / 2 - HEAD;
    const y1 = Math.max(...ms.map((n) => n.y)) + H / 2 + PAD;
    out[z.key] = { x: x0, y: y0, w: x1 - x0, h: y1 - y0 };
  }
  return out;
}

function groupRects(zones: Record<string, Rect>) {
  return GROUPS.map((g) => {
    const rs = g.members.map((m) => zones[m]);
    const x0 = Math.min(...rs.map((r) => r.x)) - GPAD;
    const y0 = Math.min(...rs.map((r) => r.y)) - GHEAD;
    const x1 = Math.max(...rs.map((r) => r.x + r.w)) + GPAD;
    const y1 = Math.max(...rs.map((r) => r.y + r.h)) + GPAD;
    return { ...g, x: x0, y: y0, w: x1 - x0, h: y1 - y0 };
  });
}

// Where the line from a box's centre towards (tx, ty) leaves the box.
function exitPoint(n: Node, tx: number, ty: number) {
  const dx = tx - n.x, dy = ty - n.y;
  if (dx === 0 && dy === 0) return { x: n.x, y: n.y };
  const s = Math.min((W / 2 + 6) / Math.abs(dx || 1e-9), (H / 2 + 6) / Math.abs(dy || 1e-9));
  return { x: n.x + dx * s, y: n.y + dy * s };
}

function edgeGeometry(e: Edge) {
  const a = byId[e.from], b = byId[e.to];
  const mx = (a.x + b.x) / 2, my = (a.y + b.y) / 2;
  const len = Math.hypot(b.x - a.x, b.y - a.y) || 1;
  const cx = mx + (-(b.y - a.y) / len) * e.bend, cy = my + ((b.x - a.x) / len) * e.bend;
  const p = exitPoint(a, cx, cy), q = exitPoint(b, cx, cy);
  const d = e.bend ? `M${p.x},${p.y} Q${cx},${cy} ${q.x},${q.y}` : `M${p.x},${p.y} L${q.x},${q.y}`;
  // label at the curve's midpoint
  const lx = e.bend ? 0.25 * p.x + 0.5 * cx + 0.25 * q.x : (p.x + q.x) / 2;
  const ly = e.bend ? 0.25 * p.y + 0.5 * cy + 0.25 * q.y : (p.y + q.y) / 2;
  return { d, lx, ly };
}

export function Board({ logo, logoDark }: { logo: string; logoDark: string }) {
  const zones = useMemo(zoneRects, []);
  const groups = useMemo(() => groupRects(zones), [zones]);
  const bounds = useMemo(() => {
    const x0 = Math.min(...groups.map((g) => g.x)), y0 = Math.min(...groups.map((g) => g.y));
    const x1 = Math.max(...groups.map((g) => g.x + g.w)), y1 = Math.max(...groups.map((g) => g.y + g.h));
    return { x: x0, y: y0, w: x1 - x0, h: y1 - y0 };
  }, [groups]);

  const [sel, setSel] = useState<string | null>(null);
  const [allLinks, setAllLinks] = useState(false);
  const [view, setView] = useState({ x: 0, y: 0, k: 0.5 });
  const [dark, setDark] = useState(false);
  const [hint, setHint] = useState(true);
  useEffect(() => {
    const saved = localStorage.getItem("atlas-theme");
    setDark(saved ? saved === "dark" : matchMedia("(prefers-color-scheme: dark)").matches);
    const t = setTimeout(() => setHint(false), 5000);
    return () => clearTimeout(t);
  }, []);
  const toggleTheme = () =>
    setDark((d) => {
      localStorage.setItem("atlas-theme", d ? "light" : "dark");
      return !d;
    });
  const svgRef = useRef<SVGSVGElement>(null);
  const drag = useRef<{ x: number; y: number; vx: number; vy: number; moved: boolean } | null>(null);

  const fit = useCallback(() => {
    const el = svgRef.current;
    if (!el) return;
    const { width, height } = el.getBoundingClientRect();
    const right = sel && width > 900 ? 560 : 0;
    const top = 84, pad = 24;
    const k = Math.min((width - right - 2 * pad) / bounds.w, (height - top - 2 * pad) / bounds.h);
    setView({
      k,
      x: pad + (width - right - 2 * pad - bounds.w * k) / 2 - bounds.x * k,
      y: top + pad + (height - top - 2 * pad - bounds.h * k) / 2 - bounds.y * k,
    });
  }, [bounds, sel]);

  useEffect(() => {
    fit();
    addEventListener("resize", fit);
    return () => removeEventListener("resize", fit);
  }, [fit]);

  useEffect(() => {
    const el = svgRef.current;
    if (!el) return;
    const onWheel = (ev: WheelEvent) => {
      ev.preventDefault();
      const r = el.getBoundingClientRect();
      const px = ev.clientX - r.left, py = ev.clientY - r.top;
      setView((v) => {
        const k = Math.min(2.5, Math.max(0.15, v.k * Math.exp(-ev.deltaY * 0.0015)));
        return { k, x: px - ((px - v.x) * k) / v.k, y: py - ((py - v.y) * k) / v.k };
      });
    };
    el.addEventListener("wheel", onWheel, { passive: false });
    return () => el.removeEventListener("wheel", onWheel);
  }, []);

  useEffect(() => {
    const onKey = (ev: KeyboardEvent) => ev.key === "Escape" && setSel(null);
    addEventListener("keydown", onKey);
    return () => removeEventListener("keydown", onKey);
  }, []);

  const linked = (e: Edge) => sel !== null && (e.from === sel || e.to === sel);
  const shown = EDGES.filter((e) => e.main || allLinks || linked(e));
  const node = sel ? byId[sel] : null;

  return (
    <div className={`fixed inset-0 overflow-hidden bg-paper text-ink ${dark ? "atlas-dark" : ""}`} data-lenis-prevent>
      <svg
        ref={svgRef}
        className="absolute inset-0 h-full w-full cursor-grab touch-none select-none active:cursor-grabbing"
        role="img"
        aria-label="Diaspore architecture map"
        onPointerDown={(ev) => {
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
            const id = (ev.target as Element).closest?.("[data-node]")?.getAttribute("data-node");
            setSel(id ?? null);
          }
        }}
      >
        <defs>
          <marker id="arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse">
            <path d="M0,0 L10,5 L0,10 z" fill="var(--c-faint)" />
          </marker>
          <marker id="arrow-on" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse">
            <path d="M0,0 L10,5 L0,10 z" fill="var(--c-ink)" />
          </marker>
        </defs>
        <g transform={`translate(${view.x},${view.y}) scale(${view.k})`}>
          {groups.map((g) => (
            <g key={g.label}>
              <rect x={g.x} y={g.y} width={g.w} height={g.h} fill="none" stroke={RAMP[g.label][1]} strokeOpacity={0.55} strokeWidth={2} strokeDasharray="10 8" />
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
                <rect x={r.x} y={r.y} width={r.w} height={r.h} fill={zoneRamp(z.key)[2]} fillOpacity={dark ? 0.06 : 0.09} stroke="var(--c-line)" strokeWidth={1.5} />
                <rect x={r.x + 20} y={r.y + 22} width={10} height={10} fill={zoneRamp(z.key)[1]} />
                <text x={r.x + 40} y={r.y + 32} className="fill-muted font-mono uppercase" fontSize={15} letterSpacing="0.08em">{z.label}</text>
              </g>
            );
          })}
          {shown.map((e) => {
            const { d } = edgeGeometry(e);
            const on = linked(e);
            return (
              <path
                key={`${e.from}-${e.to}`}
                d={d}
                fill="none"
                stroke={on ? "var(--c-ink)" : "var(--c-faint)"}
                strokeWidth={on ? 2.4 : 1.5}
                strokeDasharray={e.dashed ? "6 6" : undefined}
                markerEnd={`url(#${on ? "arrow-on" : "arrow"})`}
                markerStart={e.both ? `url(#${on ? "arrow-on" : "arrow"})` : undefined}
                opacity={sel && !on ? 0.35 : 1}
              />
            );
          })}
          {shown.map((e) => {
            const { lx, ly } = edgeGeometry(e);
            const on = linked(e);
            return (
              <text
                key={`l-${e.from}-${e.to}`}
                x={lx}
                y={ly}
                textAnchor="middle"
                dominantBaseline="middle"
                className={`font-mono ${on ? "fill-ink" : "fill-muted"}`}
                fontSize={13}
                stroke="var(--c-paper)"
                strokeWidth={4}
                paintOrder="stroke"
                opacity={sel && !on ? 0.35 : 1}
              >
                {e.label}
              </text>
            );
          })}
          {NODES.map((n) => {
            const on = n.id === sel;
            return (
              <g key={n.id} data-node={n.id} className="cursor-pointer" tabIndex={0} role="button" aria-label={n.label}
                onKeyDown={(ev) => (ev.key === "Enter" || ev.key === " ") && setSel(n.id)}>
                <rect x={n.x - W / 2} y={n.y - H / 2} width={W} height={H} fill="var(--c-card)"
                  stroke={on ? zoneRamp(n.g)[0] : "var(--c-line)"} strokeWidth={on ? 3 : 1.5} />
                <Cells x={n.x - W / 2} y={n.y - H / 2} size={H / 6} cols={1} rows={6} ramp={zoneRamp(n.g)} seed={n.id} />
                <text x={n.x + 6} y={n.y - 8} textAnchor="middle" className="fill-ink font-sans" fontSize={19} fontWeight={600}>{n.label}</text>
                <text x={n.x + 6} y={n.y + 18} textAnchor="middle" className="fill-muted font-sans" fontSize={14}>{n.sub}</text>
              </g>
            );
          })}
        </g>
      </svg>

      <header className="pointer-events-none absolute inset-x-0 top-0 flex items-start justify-between gap-3 p-3">
        <a href={`${process.env.NEXT_PUBLIC_BASE_PATH ?? ""}/`} aria-label="Diaspore home" className="pointer-events-auto flex items-center gap-3 border border-line bg-card py-1.5 pl-2 pr-4 shadow-[0_1px_2px_rgb(0_0_0/.06),0_8px_24px_-12px_rgb(0_0_0/.18)]">
          <span className="block leading-none text-ink [&_svg]:h-10 [&_svg]:w-auto" dangerouslySetInnerHTML={{ __html: dark ? logoDark : logo }} />
          <span className="h-6 w-px bg-line" />
          <span className="text-[15px] text-muted">Architecture</span>
        </a>
        <div className="pointer-events-auto flex items-center gap-1 border border-line bg-card p-1 text-[14px] font-medium shadow-[0_1px_2px_rgb(0_0_0/.06),0_8px_24px_-12px_rgb(0_0_0/.18)]">
          <button className="h-9 px-3 hover:bg-paper" onClick={() => setView((v) => ({ ...v, k: Math.max(0.15, v.k / 1.25) }))} aria-label="Zoom out">−</button>
          <span className="min-w-12 text-center font-mono text-[12px] text-muted tabular-nums">{Math.round(view.k * 100)}%</span>
          <button className="h-9 px-3 hover:bg-paper" onClick={() => setView((v) => ({ ...v, k: Math.min(2.5, v.k * 1.25) }))} aria-label="Zoom in">+</button>
          <span className="mx-1 h-5 w-px bg-line" />
          <button className="h-9 px-3 hover:bg-paper" onClick={fit}>Fit</button>
          <button className={`h-9 px-3 ${allLinks ? "bg-ink text-paper" : "hover:bg-paper"}`} onClick={() => setAllLinks((a) => !a)} aria-pressed={allLinks}>All links</button>
          <span className="mx-1 h-5 w-px bg-line" />
          <button className="h-9 px-3 hover:bg-paper" onClick={toggleTheme} aria-label={dark ? "Switch to light mode" : "Switch to dark mode"}>
            {dark ? "☀ Light" : "☾ Dark"}
          </button>
        </div>
      </header>

      {!node && (
        <p className={`pointer-events-none absolute bottom-4 left-1/2 -translate-x-1/2 border border-line bg-card px-4 py-2 text-[14px] text-muted transition-opacity duration-700 ease-out-expo ${hint ? "opacity-100" : "opacity-0"}`}>
          Click a box to see what it takes, what it gives, and its code. Drag to move, scroll to zoom.
        </p>
      )}

      {node && <Drawer node={node} onClose={() => setSel(null)} onPick={setSel} />}
    </div>
  );
}

function Drawer({ node, onClose, onPick }: { node: Node; onClose: () => void; onPick: (id: string) => void }) {
  const ins = EDGES.filter((e) => e.to === node.id);
  const outs = EDGES.filter((e) => e.from === node.id);
  return (
    <aside className="absolute inset-x-2 bottom-2 top-auto h-[70vh] overflow-y-auto border border-line bg-card p-6 md:inset-x-auto md:bottom-3 md:right-3 md:top-[76px] md:h-auto md:w-[540px]">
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
