# Diaspore site

The Diaspore website, live at <https://ru-dr.github.io/diaspore/>. For now it is a single
landing page. The architecture diagram is the
`/architecture/` page ([`app/architecture`](app/architecture)), linked from the nav, the hero and
the footer: click a component to see what it takes, what it gives, and its code; "Trace a run" walks through one run step by step; the layout buttons rearrange the groups to fit the screen. Its content is in
[`app/architecture/data.ts`](app/architecture/data.ts). The old `/atlas/` address shows the same page.

The social preview images (`og/home.png`, `og/architecture.png`, 1200×630) are drawn at build time from [`lib/og.tsx`](lib/og.tsx) by the routes in [`app/og`](app/og): the nav lockup, a title, a line of text and the seed as a large mosaic in the hero's style (a violet block where it shows as a heat map, a thin frame where its cells show bare), on a dark dotted ground.

Built with Next.js as a static export (`output: "export"`), so GitHub Pages serves plain files.

## Run it

```sh
cd site
npm install
npm run dev      # http://localhost:3000
npm run build    # writes the static site to out/
```

## How it fits together

- `app/page.tsx` is the page, styled with Tailwind v4 classes and laid out to `DESIGN.md`: a wide
  hero (one square print with the headline on it), what Diaspore controls, questions, a closing
  call to action and a one-line footer.
- `app/components/mosaic-core.ts` holds what every mosaic shares: the seed, hash and noise, the
  seven-step colour ramps and the letter atlas.
- `app/components/SeedMosaic.tsx` is the hero print: the seed as a living mosaic built from the
  mark's own bars (`seed-geometry.ts`, written by `scripts/seed-geometry.mjs`), three tile rows per
  mark row. A slow noise field keeps moving every cell along its ramp, so the squares change over
  time. Pappus bubbles sit still on springs until pushed. A thin Ink frame and a violet block
  lie over it and can be dragged. Hover warms cells and pushes bubbles aside; a click sends a ring;
  idle, an autopilot plays with it. `HeroArt.tsx` lays it out with the headline and the sound
  switch; `HalftoneTitle.tsx` sets headlines as level rows of dots that lean away from the pointer.
- `app/components/MosaicScene.tsx` draws the smaller mosaic scenes in the other sections: time,
  network, chance and crash in the 2×2 grid, a conversation ("ask") beside the questions, and a
  marker on a map with a new address on every drop ("pin") in the closing. Same hover and click
  as the hero.
- `app/components/sfx.ts` synthesises the hero's sounds with Web Audio (no audio files): a pluck per
  cell, pitched by height and panned by position, and a low "drop" on click, through a short echo.
  Sound stays off until the visitor turns it on.
- The closing call to action repeats the hero's language: a halftone headline beside the
  pin scene, then a one-line footer.
- Re-run the geometry script if `docs/assets/mark-color.svg` changes. Everything that moves
  draws in whole device pixels, pauses off screen and holds still under reduced motion.
- `app/components/Reveal.tsx` and `SmoothScroll.tsx` (Lenis) handle scroll reveals and eased
  scrolling; both are off under reduced motion.
- `app/globals.css` only imports Tailwind and declares the light brand tokens from
  [`docs/brand-guide.md`](../docs/brand-guide.md) (Paper, Ink, the seed gradient), Geist as the
  display font and the reveal transitions. The ground is plain Paper. Text colours meet WCAG AA: `muted` is
  for small text, `faint` only for large text, icons and decoration.
- `lib/brand.ts` reads the lockup SVG from `docs/assets` at build time and inlines it; the
  wordmark takes the Ink colour. For the nav, `mosaicLockupSvg` swaps the mark's bars for mosaic
  cells (`lib/mosaic-mark.ts`, built from `seed-geometry.ts` and the shared ramps), so the logo
  matches the art. The file is never retyped.
- `scripts/mosaic-banner.ts` (`npm run banner`) puts the same mosaic mark into the README banners
  in `docs/assets` and squares their corners. Node runs it directly (type stripping), which is why
  `lib/mosaic-mark.ts` imports with `.ts` extensions.
- `scripts/copy-brand.mjs` copies the favicon, social image, and the Atlas's logo files from
  `docs/assets` into `public/` before every dev and build run. Those copies are ignored by Git.
- The site is light only. The Atlas keeps its own theme switch.

## Deploying

The `Pages` workflow builds the site and deploys `out/` on every push to `main` that touches
`site/` or `docs/assets/`. It sets `PAGES_BASE_PATH` to `/diaspore`, which `next.config.mjs`
uses as the base path; locally it is empty.
