// The brand files live once, in docs/assets. Copy the ones the site serves into
// public/ before dev and build, so nothing is duplicated in Git.
import { cpSync, mkdirSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const site = join(dirname(fileURLToPath(import.meta.url)), "..");
const assets = join(site, "..", "docs", "assets");

const copies = {
  "public/brand": ["favicon.svg", "favicon-32.png", "apple-touch-icon.png", "social-preview.png"],
  // The Atlas is a plain static page; it loads its logo and favicon from atlas/assets.
  "public/atlas/assets": ["favicon.svg", "logo-lockup-color.svg", "logo-lockup-color-dark.svg"],
};

for (const [dir, files] of Object.entries(copies)) {
  mkdirSync(join(site, dir), { recursive: true });
  for (const f of files) cpSync(join(assets, f), join(site, dir, f));
}
console.log("brand: copied assets from docs/assets");
