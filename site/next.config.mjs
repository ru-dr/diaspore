import { PHASE_DEVELOPMENT_SERVER } from "next/constants.js";

// Static export for GitHub Pages. The Pages workflow sets PAGES_BASE_PATH to the
// repository path (/diaspore); locally it is empty, so the site serves from /.
const basePath = process.env.PAGES_BASE_PATH ?? "";

/** @type {(phase: string) => import('next').NextConfig} */
export default (phase) => ({
  output: "export",
  basePath,
  trailingSlash: true,
  images: { unoptimized: true },
  env: { NEXT_PUBLIC_BASE_PATH: basePath },
  agentRules: false,
  experimental: { agentUpgrade: false },
  // The exported site serves public/atlas/index.html at /atlas/ on its own. The dev server
  // does not map folders to index.html, so point it there by hand (dev only: rewrites are
  // not allowed in a static export).
  ...(phase === PHASE_DEVELOPMENT_SERVER && {
    async rewrites() {
      return [{ source: "/atlas", destination: "/atlas/index.html" }];
    },
  }),
});
