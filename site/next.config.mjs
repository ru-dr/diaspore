// Static export for GitHub Pages. The Pages workflow sets PAGES_BASE_PATH to the
// repository path (/diaspore); locally it is empty, so the site serves from /.
const basePath = process.env.PAGES_BASE_PATH ?? "";

/** @type {import('next').NextConfig} */
export default {
  output: "export",
  basePath,
  trailingSlash: true,
  images: { unoptimized: true },
  env: { NEXT_PUBLIC_BASE_PATH: basePath },
  agentRules: false,
  experimental: { agentUpgrade: false },
};
