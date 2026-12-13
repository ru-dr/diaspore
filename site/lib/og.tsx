// The social preview (Open Graph) image, drawn at build time by each route's opengraph-image.tsx.
// Dark ground with the architecture page's square dots, the nav lockup on the left with a title and a line of
// text, and the seed as a large mosaic on the right. Geist is read from the geist package.
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { ImageResponse } from "next/og";
import { lockupSvg } from "./brand.ts";
import { markCells, withMosaicMark } from "./mosaic-mark.ts";

export const ogSize = { width: 1200, height: 630 };

const fonts = join(process.cwd(), "node_modules", "geist", "dist", "fonts");
const font = (dir: string, file: string) => readFileSync(join(fonts, dir, file));
const uri = (svg: string) => `data:image/svg+xml;base64,${Buffer.from(svg).toString("base64")}`;

// The hero's two pieces, as in SeedMosaic: a solid violet block, under which the seed shows as a
// heat map, and a thin frame, under which the cells show bare, as outlines.
const BLOCK = "#5F3AAF";
const HEAT = ["#C9572E", "#EC913C", "#EC913C", "#F6B35A", "#FFD98A", "#2F6FE6"]; // hot cells, and the odd blue bubble
const PAPER = "#F5F4F0", GROUND = "#121211";

// The mark's mosaic cells (dark ramps) cropped to the cells, with the block and the frame laid over
// parts of the head. Positions are fractions of the art's box.
function seedArt() {
  const cellsSvg = markCells({ dark: true });
  const rects = [...cellsSvg.matchAll(/x="([\d.]+)" y="([\d.]+)" width="([\d.]+)" height="[\d.]+" fill="([^"]+)"/g)].map((m) => ({ x: +m[1], y: +m[2], w: +m[3], fill: m[4] }));
  const x0 = Math.min(...rects.map((r) => r.x)) - 30, y0 = Math.min(...rects.map((r) => r.y)) - 10;
  const x1 = Math.max(...rects.map((r) => r.x + r.w)) + 30, y1 = Math.max(...rects.map((r) => r.y + r.w)) + 10;
  const W = x1 - x0, H = y1 - y0;
  const box = (fx: number, fy: number, fw: number, fh: number) => ({ x: x0 + fx * W, y: y0 + fy * H, w: fw * W, h: fh * H });
  const block = box(0.6, 0.27, 0.36, 0.25);
  const frame = box(0.07, 0.03, 0.36, 0.3);
  const inside = (r: { x: number; y: number; w: number }, b: { x: number; y: number; w: number; h: number }) => {
    const cx = r.x + r.w / 2, cy = r.y + r.w / 2;
    return cx > b.x && cx < b.x + b.w && cy > b.y && cy < b.y + b.h;
  };
  const out = rects.map((r) => {
    let h = Math.imul(Math.round(r.x * 10) ^ 0x9e3779b9, 0x85ebca6b) ^ Math.imul(Math.round(r.y * 10), 0xc2b2ae35);
    h = Math.imul(h ^ (h >>> 15), 0x2c1b3c6d) >>> 0;
    if (inside(r, block)) return `<rect x="${r.x}" y="${r.y}" width="${r.w}" height="${r.w}" fill="${HEAT[h % HEAT.length]}"/>`;
    if (inside(r, frame)) return `<rect x="${r.x + 0.9}" y="${r.y + 0.9}" width="${r.w - 2.4}" height="${r.w - 2.4}" fill="none" stroke="${PAPER}" stroke-opacity="0.75" stroke-width="0.7"/>`;
    return `<rect x="${r.x}" y="${r.y}" width="${r.w}" height="${r.w}" fill="${r.fill}"/>`;
  });
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="${x0} ${y0} ${W} ${H}">`
    + `<rect x="${block.x}" y="${block.y}" width="${block.w}" height="${block.h}" fill="${BLOCK}"/>`
    + `<g shape-rendering="crispEdges">${out.join("")}</g>`
    + `<rect x="${frame.x}" y="${frame.y}" width="${frame.w}" height="${frame.h}" fill="none" stroke="${PAPER}" stroke-width="1.1"/>`
    + `</svg>`;
  return { svg, ratio: W / H };
}

const dots = `<svg xmlns="http://www.w3.org/2000/svg" width="1200" height="630"><defs><pattern id="d" width="24" height="24" patternUnits="userSpaceOnUse"><rect x="0" y="0" width="2" height="2" fill="#8A867B" fill-opacity="0.35"/></pattern></defs><rect width="1200" height="630" fill="${GROUND}"/><rect width="1200" height="630" fill="url(#d)"/></svg>`;

export function ogImage({ title, text, tag }: { title: string; text: string; tag: string }) {
  const logo = withMosaicMark(lockupSvg("mg-og"), { dark: true }).replace(/currentColor/g, PAPER);
  const vb = logo.match(/viewBox="[\d.]+ [\d.]+ ([\d.]+) ([\d.]+)"/)!;
  const logoH = 96, logoW = (logoH * +vb[1]) / +vb[2];
  const art = seedArt();
  const artH = 500;
  return new ImageResponse(
    (
      <div style={{ width: "100%", height: "100%", display: "flex", position: "relative", fontFamily: "Geist", color: PAPER }}>
        <img src={uri(dots)} width={1200} height={630} style={{ position: "absolute", left: 0, top: 0 }} />
        <img src={uri(art.svg)} height={artH} width={artH * art.ratio} style={{ position: "absolute", right: 40, top: (630 - artH) / 2 }} />
        <div style={{ display: "flex", flexDirection: "column", justifyContent: "space-between", padding: "64px 72px", width: 760, height: "100%" }}>
          <img src={uri(logo)} width={logoW} height={logoH} style={{ marginLeft: -18 }} />
          <div style={{ display: "flex", flexDirection: "column" }}>
            <div style={{ fontSize: 92, fontWeight: 600, letterSpacing: "-0.035em", lineHeight: 0.98 }}>{title}</div>
            <div style={{ marginTop: 26, fontSize: 30, lineHeight: 1.35, color: "#ADA99C", maxWidth: 640 }}>{text}</div>
          </div>
          <div style={{ display: "flex", alignItems: "center", fontFamily: "Geist Mono", fontSize: 21, color: PAPER }}>
            <div style={{ display: "flex", border: `1.5px solid ${PAPER}`, padding: "7px 14px" }}>{tag}</div>
          </div>
        </div>
      </div>
    ),
    {
      ...ogSize,
      fonts: [
        { name: "Geist", data: font("geist-sans", "Geist-SemiBold.ttf"), weight: 600, style: "normal" },
        { name: "Geist", data: font("geist-sans", "Geist-Regular.ttf"), weight: 400, style: "normal" },
        { name: "Geist Mono", data: font("geist-mono", "GeistMono-Medium.ttf"), weight: 500, style: "normal" },
      ],
    },
  );
}
