// Shared by every mosaic on the site (the hero seed and the smaller patches): one seed, one hash,
// one noise, one palette, one set of letters. Keeping them here keeps every mosaic the same style.

export const SEED = 8837421;
export const GLYPHS = "DSPR5KX?>N#L";
export const DOT = GLYPHS.length; // the atlas slot after the letters holds a dot
export const INK = "#0B0513";
export const VIOLET = "#5A1DC7";
export const MAUVE = "#A8708A";
// Seven steps per band, dark → light, crossing hues: every band shares the same black and violet
// shadows, then climbs through its own colours to a warm cream. Step 4 holds the brand's seed colour.
export const RAMPS = [
  [INK, VIOLET, "#1F7A5C", "#2FAE4E", "#5FD85A", "#B8F27A", "#F4FBD6"],
  [INK, VIOLET, MAUVE, "#D9821C", "#EDB52B", "#FFD86B", "#FFF1C9"],
  [INK, VIOLET, MAUVE, "#D9402A", "#F26B5E", "#FF9E8A", "#FFE9DA"],
];
export const PALETTE = RAMPS.flat();

export function hash(x: number, y: number) {
  let n = Math.imul(x | 0, 0x2c1b3c6d) ^ Math.imul(y | 0, 0x297a2d39) ^ SEED;
  n = Math.imul(n ^ (n >>> 15), 0x85ebca6b);
  n = Math.imul(n ^ (n >>> 13), 0xc2b2ae35);
  return ((n ^ (n >>> 16)) >>> 0) / 4294967296;
}

export function noise(x: number, y: number) {
  const xi = Math.floor(x);
  const yi = Math.floor(y);
  const u = x - xi;
  const v = y - yi;
  const su = u * u * (3 - 2 * u);
  const sv = v * v * (3 - 2 * v);
  const a = hash(xi, yi);
  const b = hash(xi + 1, yi);
  const c = hash(xi, yi + 1);
  const d = hash(xi + 1, yi + 1);
  return a + (b - a) * su + (c - a) * sv + (a - b - c + d) * su * sv;
}

export const clamp = (v: number, a: number, b: number) => (v < a ? a : v > b ? b : v);

/** Palette index for a cell: band ramp, a resting step plus offsets; a passing ring lifts it lighter. */
export function toneOf(band: number, e: number, wave: number) {
  if (wave) e += (5.4 - e) * wave;
  return band * 7 + (e < 0 ? 0 : e > 6 ? 6 : Math.round(e));
}

/** The letters (and a dot) drawn once in Ink, to be stamped cell by cell. */
export function glyphAtlas(cell: number, dpr: number, font: string) {
  const tile = Math.max(8, Math.round(cell * dpr));
  const a = document.createElement("canvas");
  a.width = tile * (GLYPHS.length + 1);
  a.height = tile;
  const g = a.getContext("2d");
  if (g) {
    g.fillStyle = INK;
    g.font = `700 ${tile * 0.64}px ${font}`;
    g.textAlign = "center";
    g.textBaseline = "middle";
    for (let i = 0; i < GLYPHS.length; i++) g.fillText(GLYPHS[i], tile * (i + 0.5), tile * 0.54);
    g.beginPath();
    g.arc(tile * (DOT + 0.5), tile * 0.5, tile * 0.17, 0, Math.PI * 2);
    g.fill();
  }
  return { atlas: a, tile };
}

export function monoFont() {
  return (getComputedStyle(document.body).getPropertyValue("--font-geist-mono").trim() || "ui-monospace") + ", monospace";
}

/**
 * Size a canvas to its parent in whole device pixels, so cells land on the pixel grid and stay
 * crisp (a canvas scaled by even a fraction of a pixel looks soft). Returns the CSS size and ratio.
 */
/** Device pixels per CSS pixel, up to 3 so phones get a full-resolution canvas, never a stretched one. */
export const pixelRatio = () => Math.min(3, devicePixelRatio || 1);

/** Size a canvas to its parent in whole device pixels. */
export function fitCanvas(canvas: HTMLCanvasElement) {
  const parent = canvas.parentElement ?? canvas;
  const r = parent.getBoundingClientRect();
  const dpr = pixelRatio();
  const bw = Math.floor(r.width * dpr);
  const bh = Math.floor(r.height * dpr);
  canvas.width = bw;
  canvas.height = bh;
  canvas.style.width = `${bw / dpr}px`;
  canvas.style.height = `${bh / dpr}px`;
  snapCanvas(canvas, dpr);
  return { W: bw / dpr, H: bh / dpr, dpr };
}

/**
 * Nudge a canvas onto the device-pixel grid. A canvas whose page position falls between device
 * pixels (fractional grid columns, centred containers) is resampled by the browser and goes soft.
 */
export function snapCanvas(canvas: HTMLCanvasElement, dpr: number) {
  canvas.style.translate = "";
  const r = canvas.getBoundingClientRect();
  const x = r.left * dpr;
  const y = (r.top + scrollY) * dpr;
  const dx = (Math.round(x) - x) / dpr;
  const dy = (Math.round(y) - y) / dpr;
  if (Math.abs(dx) > 0.001 || Math.abs(dy) > 0.001) canvas.style.translate = `${dx}px ${dy}px`;
}

/** Re-snap after anything that moves the canvas without resizing it: reveal transitions, layout shifts. */
export function keepSnapped(canvas: HTMLCanvasElement, dpr: () => number) {
  const snap = () => snapCanvas(canvas, dpr());
  document.addEventListener("transitionend", snap);
  addEventListener("resize", snap);
  return () => {
    document.removeEventListener("transitionend", snap);
    removeEventListener("resize", snap);
  };
}

export function crispCell(size: number, dpr: number) {
  return Math.max(2, Math.round((size * dpr) / 2) * 2) / dpr;
}

/**
 * Outline cells in Ink without double lines and without spilling past the colour: each line sits
 * inside its cell, and where two outlined cells touch only one of them draws the shared edge (the
 * cell on the left owns a vertical edge, the cell above owns a horizontal one).
 */
export function outlineCells(ctx: CanvasRenderingContext2D, cells: [number, number][], T: number, lw: number) {
  const on = new Set(cells.map(([i, j]) => i * 65536 + j));
  const h = lw / 2;
  ctx.beginPath();
  for (const [i, j] of cells) {
    const x = i * T;
    const y = j * T;
    if (!on.has((i - 1) * 65536 + j)) {
      ctx.moveTo(x + h, y);
      ctx.lineTo(x + h, y + T);
    }
    if (!on.has(i * 65536 + j - 1)) {
      ctx.moveTo(x, y + h);
      ctx.lineTo(x + T, y + h);
    }
    ctx.moveTo(x + T - h, y);
    ctx.lineTo(x + T - h, y + T);
    ctx.moveTo(x, y + T - h);
    ctx.lineTo(x + T, y + T - h);
  }
  ctx.lineWidth = lw;
  ctx.strokeStyle = INK;
  ctx.stroke();
}
