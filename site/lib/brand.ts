// Reads the brand SVGs from docs/assets at build time and ties them to the page tokens:
// the wordmark takes currentColor, the seed gradient takes --seed-1..3. The files stay the
// single source; nothing is retyped or redrawn here.
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { withMosaicMark } from "./mosaic-mark.ts";

const assets = join(process.cwd(), "..", "docs", "assets");

function themed(file: string, id: string): string {
  return readFileSync(join(assets, file), "utf8")
    .replace(/<\?xml[^>]*>\s*/, "")
    .replace(/<svg([^>]*)>/, (_m, attrs: string) => `<svg${attrs.replace(/\s(width|height)="[^"]*"/g, "")}>`)
    .replace(/fill="#1A1A18"/g, 'fill="currentColor"')
    .replace(/stop-color="#5FD85A"/g, 'style="stop-color:var(--seed-1)"')
    .replace(/stop-color="#EDB52B"/g, 'style="stop-color:var(--seed-2)"')
    .replace(/stop-color="#F26B5E"/g, 'style="stop-color:var(--seed-3)"')
    .replace(/id="mg"/g, `id="${id}"`)
    .replace(/url\(#mg\)/g, `url(#${id})`);
}

export const lockupSvg = (id: string) =>
  themed("logo-lockup-color.svg", id).replace("<svg", '<svg role="img" aria-label="Diaspore"');

// The nav lockup with its mark in mosaic cells (lib/mosaic-mark.ts).
export const mosaicLockupSvg = (id: string) => withMosaicMark(lockupSvg(id));
