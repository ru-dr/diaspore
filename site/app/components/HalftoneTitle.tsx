"use client";

import { useEffect, useRef } from "react";
import { keepSnapped, pixelRatio, snapCanvas } from "./mosaic-core";

// A headline set in halftone: the words are drawn once off screen, softened, and read back as rows
// of dots whose size follows the ink underneath. Rows stay level (they are clock ticks); dots near
// the pointer shrink and lean away from it, then settle back. Decorative: the real text sits in the
// h1 beside it for screen readers.

type Dot = { x: number; y: number; r: number; ph: number };

export function HalftoneTitle({ lines, className = "" }: { lines: string[]; className?: string }) {
  const ref = useRef<HTMLCanvasElement>(null);
  const text = lines.join("\n");

  useEffect(() => {
    const canvas = ref.current;
    if (!canvas) return;
    const ctx = canvas.getContext("2d");
    if (!ctx) return;
    const rows = text.split("\n");
    const reduced = matchMedia("(prefers-reduced-motion: reduce)").matches;

    let W = 0;
    let H = 0;
    let dpr = 1;
    let dots: Dot[] = [];
    let pitch = 6;
    let ink = "#1A1A18";
    let raf = 0;
    let visible = true;
    const T0 = performance.now();
    const ptr = { x: -1e4, y: -1e4, at: 0 };
    let settle = 0; // seconds of motion left after the last pointer move

    const build = () => {
      const w = canvas.parentElement?.getBoundingClientRect().width ?? 0;
      if (!w) return;
      const cs = getComputedStyle(canvas);
      ink = cs.color || ink;
      const family = cs.fontFamily || "sans-serif";
      dpr = pixelRatio();

      // Fit the widest line to the width.
      const probe = document.createElement("canvas").getContext("2d");
      if (!probe) return;
      probe.font = `500 100px ${family}`;
      const widest = Math.max(...rows.map((l) => probe.measureText(l).width));
      const size = Math.min(220, (100 * w) / (widest * 1.02));
      const lead = size * 0.92;
      W = w;
      H = Math.ceil(lead * (rows.length - 1) + size * 1.08); // room for descenders
      // whole device pixels, so the canvas is never resampled
      canvas.width = Math.floor(W * dpr);
      canvas.height = Math.round(H * dpr);
      W = canvas.width / dpr;
      H = canvas.height / dpr;
      canvas.style.width = `${W}px`;
      canvas.style.height = `${H}px`;
      snapCanvas(canvas, dpr);

      // Draw the words off screen at 1x, then build a summed-area table for a cheap box blur.
      const ow = Math.ceil(W);
      const oh = Math.ceil(H);
      const off = document.createElement("canvas");
      off.width = ow;
      off.height = oh;
      const o = off.getContext("2d", { willReadFrequently: true });
      if (!o) return;
      o.font = `500 ${size}px ${family}`;
      o.textBaseline = "alphabetic";
      o.fillStyle = "#000";
      rows.forEach((l, i) => o.fillText(l, 0, lead * i + size * 0.8));
      const img = o.getImageData(0, 0, ow, oh).data;
      const sat = new Float64Array((ow + 1) * (oh + 1));
      for (let y = 0; y < oh; y++) {
        let row = 0;
        for (let x = 0; x < ow; x++) {
          row += img[(y * ow + x) * 4 + 3] / 255;
          sat[(y + 1) * (ow + 1) + x + 1] = sat[y * (ow + 1) + x + 1] + row;
        }
      }
      const boxAvg = (cx: number, cy: number, r: number) => {
        const x0 = Math.max(0, Math.floor(cx - r));
        const x1 = Math.min(ow, Math.ceil(cx + r));
        const y0 = Math.max(0, Math.floor(cy - r));
        const y1 = Math.min(oh, Math.ceil(cy + r));
        const a = (x1 - x0) * (y1 - y0);
        if (a <= 0) return 0;
        return (sat[y1 * (ow + 1) + x1] - sat[y0 * (ow + 1) + x1] - sat[y1 * (ow + 1) + x0] + sat[y0 * (ow + 1) + x0]) / a;
      };

      // dots just touch inside the letters: solid enough to read, still dots
      pitch = Math.max(3.5, size / 14);
      dots = [];
      for (let y = pitch / 2; y < oh; y += pitch)
        for (let x = pitch / 2; x < ow; x += pitch) {
          const v = boxAvg(x, y, pitch * 0.5);
          if (v < 0.1) continue;
          dots.push({ x, y, r: pitch * 0.56 * Math.sqrt(v), ph: (x * 0.37 + y * 0.11) % 6.28 });
        }
    };

    const draw = (ms: number) => {
      raf = 0;
      if (!W) return;
      const now = (ms - T0) / 1000;
      const reveal = reduced ? 9 : now / 1.6;
      const reach = pitch * 14;
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
      ctx.clearRect(0, 0, W, H);
      ctx.fillStyle = ink;
      ctx.beginPath();
      for (const d of dots) {
        const intro = Math.min(1, Math.max(0, reveal * 1.4 - (d.x / W) * 0.9 - 0.1));
        if (intro <= 0) continue;
        let x = d.x;
        let r = d.r * intro * intro * (3 - 2 * intro);
        if (!reduced) r *= 1 + 0.08 * Math.sin(now * 1.2 + d.ph);
        const dx = d.x - ptr.x;
        const dy = d.y - ptr.y;
        const dd = Math.hypot(dx, dy);
        if (dd < reach) {
          const f = (1 - dd / reach) ** 2;
          x += (dx / (dd || 1)) * f * pitch * 1.6; // lean sideways only: rows stay level
          r *= 1 - 0.6 * f;
        }
        if (r < 0.3) continue;
        ctx.moveTo(x + r, d.y);
        ctx.arc(x, d.y, r, 0, Math.PI * 2);
      }
      ctx.fill();
      settle -= 1 / 60;
      const intro = reveal < 2;
      if (visible && (intro || settle > 0 || !reduced)) raf = requestAnimationFrame(draw);
    };
    const kick = () => {
      if (!raf && visible) raf = requestAnimationFrame(draw);
    };

    const onMove = (e: PointerEvent) => {
      const r = canvas.getBoundingClientRect();
      ptr.x = e.clientX - r.left;
      ptr.y = e.clientY - r.top;
      settle = 1.5;
      kick();
    };

    let lastW = 0;
    const ro = new ResizeObserver(() => {
      const w = canvas.parentElement?.clientWidth ?? 0;
      if (w === lastW) return;
      lastW = w;
      build();
      kick();
    });
    if (canvas.parentElement) ro.observe(canvas.parentElement);
    const io = new IntersectionObserver(([e]) => {
      visible = e.isIntersecting;
      if (visible) kick();
    });
    io.observe(canvas);
    document.fonts?.ready.then(() => {
      build();
      kick();
    });
    addEventListener("pointermove", onMove, { passive: true });
    build();
    kick();
    const unsnap = keepSnapped(canvas, () => dpr);
    return () => {
      unsnap();
      cancelAnimationFrame(raf);
      ro.disconnect();
      io.disconnect();
      removeEventListener("pointermove", onMove);
    };
  }, [text]);

  return <canvas ref={ref} aria-hidden="true" className={`block w-full ${className}`} />;
}
