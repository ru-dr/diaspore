// The mark set in the site's mosaic style, as SVG rects in the mark's own coordinates: square
// cells half a mark row on a side (two per row, so rows join into solid fronds and frond edges
// step finely), each coloured from the hero's seven-step ramps. A cell is set when a bar covers
// 30% of it, so the slim stalk stays joined. Used by the nav logo (lib/brand.ts) and the README banners (scripts/mosaic-banner.ts).
// Imports carry their .ts extension so Node can run the banner script directly.
import { hash, RAMPS } from "../app/components/mosaic-core.ts";
import { SEED_BARS, SEED_GRADIENT } from "../app/components/seed-geometry.ts";

/** On a dark ground the darkest step (Ink) would vanish, so it is lifted to violet. */
export function markCells({ dark = false } = {}): string {
  const ROW = 14.25; // the mark's row pitch
  const cell = ROW / 2;
  const y0 = SEED_GRADIENT.y1 - 2.125;
  const span = SEED_GRADIENT.y2 - SEED_GRADIENT.y1;
  const x0 = 100;
  const rows = Math.ceil((span + ROW) / cell);
  const cols = Math.ceil(320 / cell);
  const out: string[] = [];
  for (let j = 0; j < rows; j++) {
    const y = y0 + j * cell;
    const rowTop = y0 + Math.floor(j / 2) * ROW; // the mark row this cell row belongs to
    const bars = SEED_BARS.filter(([, by]) => Math.abs(by - 2.125 - rowTop) < 1);
    const t = (j * cell) / span;
    const band = t < 0.38 ? 0 : t < 0.7 ? 1 : 2;
    for (let i = 0; i < cols; i++) {
      const x = x0 + i * cell;
      const cover = bars.reduce((c, [bx, , bw]) => c + Math.max(0, Math.min(x + cell, bx + bw) - Math.max(x, bx)), 0);
      if (cover < cell * 0.3) continue;
      const h = hash(i * 7 + 3, j * 13 + 1);
      let step = h < 0.05 ? 0 : h < 0.16 ? 1 : 2 + Math.floor(hash(i + 91, j + 17) * 4);
      if (dark && step === 0) step = 1;
      out.push(`<rect x="${x.toFixed(2)}" y="${y.toFixed(2)}" width="${cell + 0.6}" height="${cell + 0.6}" fill="${RAMPS[band][step]}"/>`);
    }
  }
  // each rect runs 0.6 past its cell into the next one: crisp edges snap rect by rect, and without
  // the overlap two neighbours can round apart and leave a hairline gap
  return `<g shape-rendering="crispEdges">${out.join("")}</g>`;
}

/** Swap the bars inside an SVG's mark group (the lockup's and banners' translate(493.72 …) group) for mosaic cells. */
export function withMosaicMark(svg: string, opts?: { dark?: boolean }): string {
  return svg
    // the first branch takes cells from an earlier run whole, so running it twice is safe
    .replace(
      /(<g transform="translate\(493[^"]*\)[^>]*>)(?:\s*<g shape-rendering="crispEdges">[\s\S]*?<\/g>|[\s\S]*?)(<\/g>)(?=\s*<\/g>)/,
      `$1${markCells(opts)}$2`,
    )
    .replace(/\s*<defs>[\s\S]*?<\/defs>/, "");
}
