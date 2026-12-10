// Rewrites the README banners in docs/assets with the mark set in mosaic cells, square corners to
// match the site. Safe to re-run: it replaces whatever sits in the mark group.
// Run from site/: npm run banner
import { readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { withMosaicMark } from "../lib/mosaic-mark.ts";

const assets = join(import.meta.dirname, "..", "..", "docs", "assets");
for (const [file, dark] of [["banner.svg", false], ["banner-dark.svg", true]] as const) {
  const path = join(assets, file);
  const svg = withMosaicMark(readFileSync(path, "utf8"), { dark }).replace(/ rx="14"/, "");
  writeFileSync(path, svg);
  console.log("wrote", file);
}
