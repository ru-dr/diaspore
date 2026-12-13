// The social preview (Open Graph) image, drawn at build time by each route's opengraph-image.tsx.
// Paper ground with the Atlas's square dots, the nav lockup on the left with a title and a line of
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

// The mark's mosaic cells on their own, cropped to the cells.
function seedArt() {
  const g = markCells();
  const rects = [...g.matchAll(/x="([\d.]+)" y="([\d.]+)" width="([\d.]+)"/g)].map((m) => [+m[1], +m[2], +m[3]]);
  const x0 = Math.min(...rects.map((r) => r[0])), y0 = Math.min(...rects.map((r) => r[1]));
  const x1 = Math.max(...rects.map((r) => r[0] + r[2])), y1 = Math.max(...rects.map((r) => r[1] + r[2]));
  return { svg: `<svg xmlns="http://www.w3.org/2000/svg" viewBox="${x0} ${y0} ${x1 - x0} ${y1 - y0}">${g}</svg>`, ratio: (x1 - x0) / (y1 - y0) };
}

const dots = `<svg xmlns="http://www.w3.org/2000/svg" width="1200" height="630"><defs><pattern id="d" width="24" height="24" patternUnits="userSpaceOnUse"><rect x="0" y="0" width="2" height="2" fill="#868278" fill-opacity="0.35"/></pattern></defs><rect width="1200" height="630" fill="#F5F4F0"/><rect width="1200" height="630" fill="url(#d)"/></svg>`;

export function ogImage({ title, text, tag }: { title: string; text: string; tag: string }) {
  const logo = withMosaicMark(lockupSvg("mg-og")).replace(/currentColor/g, "#1A1A18");
  const vb = logo.match(/viewBox="[\d.]+ [\d.]+ ([\d.]+) ([\d.]+)"/)!;
  const logoH = 96, logoW = (logoH * +vb[1]) / +vb[2];
  const art = seedArt();
  const artH = 470;
  return new ImageResponse(
    (
      <div style={{ width: "100%", height: "100%", display: "flex", position: "relative", fontFamily: "Geist", color: "#1A1A18" }}>
        <img src={uri(dots)} width={1200} height={630} style={{ position: "absolute", left: 0, top: 0 }} />
        <img src={uri(art.svg)} height={artH} width={artH * art.ratio} style={{ position: "absolute", right: 70, top: (630 - artH) / 2 }} />
        <div style={{ display: "flex", flexDirection: "column", justifyContent: "space-between", padding: "64px 72px", width: 760, height: "100%" }}>
          <img src={uri(logo)} width={logoW} height={logoH} style={{ marginLeft: -18 }} />
          <div style={{ display: "flex", flexDirection: "column" }}>
            <div style={{ fontSize: 92, fontWeight: 600, letterSpacing: "-0.035em", lineHeight: 0.98 }}>{title}</div>
            <div style={{ marginTop: 26, fontSize: 30, lineHeight: 1.35, color: "#6A675E", maxWidth: 640 }}>{text}</div>
          </div>
          <div style={{ display: "flex", alignItems: "center", fontFamily: "Geist Mono", fontSize: 21, color: "#1A1A18" }}>
            <div style={{ display: "flex", border: "1.5px solid #1A1A18", padding: "7px 14px" }}>{tag}</div>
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
