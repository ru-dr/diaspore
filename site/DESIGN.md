# Site design system

The site follows [`docs/brand-guide.md`](../docs/brand-guide.md): **neutral ground, colour inside
the seed.** This file is the one reference for every page, the Atlas included.

## Colour

The page is Paper, Ink and greys. The seed's colours appear only in the mark itself (the nav
logo and the large hero seed) and the mosaic art. Nothing else uses green or amber. The nav logo
is the lockup with its mark set in mosaic cells (`mosaicLockupSvg`): the mark's bars become
square cells half a mark row on a side, so rows join into solid fronds and frond edges step
finely (a cell is set when a bar covers 30% of it), coloured from the hero's ramps, with no letters or outlines at that size. The wordmark stays as drawn. The favicon and social files keep the
original mark.

One exception: **coral marks a failure** (the seed's base colour, the end of the story). It is
used for non-text marks only (a dot, a filled square, a row tint or a bar) and never as text
colour, because coral on white is below 4.5:1. Text beside it stays Ink.

Light only: there is no dark theme and no theme switch, except on the architecture page (`/architecture/`, once called the Atlas).

The architecture page has two exceptions. It has a light and dark switch (it follows the system until you pick one, and remembers your pick); the dark tokens are swapped inside the board only (`.atlas-dark` in `globals.css`). And each group of boxes takes one seed ramp, in the order a run flows: green for Setup, amber for the Diaspore core, violet for Florets and protocol, coral for Results. The colour sits in mosaic cells (a strip on each box, a pinch by each group and in the side panel), in the group frame and as a faint zone tint. Text stays Ink and muted.

The board sits on a canvas of small square dots (`faint`, at 28px) that pans and zooms with it. Boxes, zones, tags and panels are square. Link labels are tags (a `card` box with a `line` border) and wrap to two lines when a link is too short to show its line and arrowhead around a one-line tag. Layouts (Map, Flow, Grid, Stack, and Auto, which picks the one closest to the screen's shape) only move whole groups; boxes keep their places inside a group, and the move is animated with `ease-out-expo`. "Trace a run" steps through one run, part by part, lighting each step's links in its group's colour.

| Token | Value | Use |
|---|---|---|
| `paper` | `#F5F4F0` | Page ground, and the ground under every mosaic |
| `card` | `#FFFFFF` | The one raised surface |
| `line` | `#E6E3DC` | Every border and rule |
| `ink` | `#1A1A18` | Headings, body, primary button |
| `muted` | `#6A675E` | Secondary text, labels, small text |
| `faint` | `#868278` | Large text, icons and decoration only |
| `fail` | `#F26B5E` | Failure marks (non-text) |
| `seed-1/2/3` | light set | Inside the mark only |

No dark panels, no syntax highlighting colours, no green "ok" text: a pass is an
Ink check mark, a failure is a coral mark.

## Surfaces

- Two levels only: `paper` (ground) and `card` (raised). A card never sits inside a card; inside
  a card, separate things with `line` rules or a `paper` fill without a border.
- Square corners everywhere: the site is cut from the same grid as the mosaic. No `rounded-*`
  on cards, buttons, pills, frames or the Atlas (`border-radius: 0`). Only bubbles in the art
  are round.
- Cards and frames: `border border-line bg-card`. No shadows, except the Atlas's floating
  controls, which get one small shadow.

## Type

- Geist everywhere. Display (h1, h2, row titles): Geist Sans semibold, tracking `-0.03em`,
  leading `0.9` to `1.05`. Halftone headlines use Geist 500.
- Body: Geist, 15–17px, `leading-relaxed`, lines capped near 60ch.
- Code and data: Geist Mono, 12.5–13px, Ink on `card` or `paper`; the `$` prompt in `muted`.
- Sentence case everywhere. No eyebrow labels above headings.

## Grid and rhythm

- One container for everything, hero included: `max-w-[1920px]` with `px-4 sm:px-6 lg:px-8`.
  Nothing runs the full viewport width.
- Sections: `py-[clamp(96px,12vw,168px)]`, separated by space only: no rules between sections.
- Grids draw only the lines between their items (the 2×2 world grid: one vertical, one
  horizontal), never an outer frame and never a double line.
- Section head: h2 plus a lead paragraph, left aligned, same pattern everywhere.

## Motion

- `ease-out-expo` for every transition; entrances rise 12px and fade.
- Everything that moves follows the brand meaning: the row grid is the virtual clock. Rows
  arrive one tick at a time and never drift sideways.
- `prefers-reduced-motion`: a still final frame, never a blank.

## Art

- **Hero:** one wide square print in the container (`HeroArt`, no side card), of the seed as a
  living mosaic (`SeedMosaic`) straight on the paper: no ground colour, no border. On wide screens the
  headline sits on the print's open left side; on narrow screens it follows the print. The sound
  switch is a small square button in the print's top-right corner; there is no caption. The one
  hero button is GitHub. Above the lede a ruled tag reads "v0.1 · in active development", led
  by a 6×4 pinch of the mosaic (one cell pulses); the FAQ and footer say v0.1 too. The architecture page (`/architecture/`) is linked from the nav, beside the GitHub button in the hero ("Architecture diagram", outlined), and in the footer.
- Headlines on art (hero, closing) are set in halftone (`HalftoneTitle`): level rows of dots in
  Ink, Geist 500, dots just touching inside the letters, so they read clearly and stay dots. Dots near
  the pointer shrink and lean sideways, never up or down. The real text sits in the heading for
  screen readers.
- **One mosaic style everywhere** (`mosaic-core.ts`): square cells sized to whole device pixels (crisp at any zoom), a fine
  half-tile layer under the tiles, Ink letters, thin Ink outlines (one device pixel) on some
  cells. Outlines sit inside their cell's colour, and where two outlined cells touch only one
  draws the shared edge (`outlineCells`), so there is never a double line or a line past the colour. Each band (green, amber, coral)
  has a seven-step ramp that crosses hues: Ink black, violet `#5A1DC7`, mauve or teal, then the
  band's colours up to cream. Resting steps spread wide, so there are big black and violet
  pockets. This art is the one place colour is allowed beyond the mark. A slow noise field moves
  every cell along its ramp, so the squares change over time. Hover warms cells up the ramp; a
  click sends a ring that lights the cells it crosses. Heat cools as `exp(-1.3·dt)`.
- The hero seed adds three tile rows per mark row, rows flush with no gaps, slim fronds in the head
  (bars merge only when nearly touching) and a fuller stalk and base, pappus bubbles on springs (still until
  pushed), and two pieces that can be dragged: a thin Ink frame (the seed drops into shadow,
  shows bare, every outline bubble appears) and a solid violet block (the seed as a heat map,
  orange and black, with blue bubbles). Pieces of the mark that the cell grid leaves apart are
  tied to the main mass by a line one tile wide (`bridgeIslands`). Idle, a slow autopilot plays
  with it. Rings live 2.8s. Optional sound.
- `MosaicScene` carries the style into the rest of the page as small scenes that hint at an idea
  without drawing it literally. "Everything outside your code" is a 2×2 grid, one scene per card:
  **time** (rows are ticks; a bright "now" row jumps to the next tick with work and skips idle
  ones), **network** (three nodes trading packets: some late, some doubled, some lost),
  **chance** (one seed grows the same branching tree on every replay: at most six branches two
  cells thick, kept apart, each step joined) and **crash** (a machine
  falls apart and restarts; the link between machines splits and heals). Questions has **ask**
  (a question bubble, typing dots, then a longer answer; darker cells read as words). The closing
  has **pin** (a coral marker drops onto a fully filled map of land and water and rings out; a
  cream plate across the bottom types the spot's address, `S<seed>-T<step>` in hex, a new one on
  every drop, spread to the full width). Cells marked quiet (words, marker, plate) never get a
  letter or outline. Scenes sit straight on the paper: no ground, no border. Cells shrink on
  small screens (down to 6px) so every scene keeps about 42 columns on phones and tablets.
- **Closing:** no panel: the halftone headline and the GitHub button on the left, the pin
  scene on the right. The footer is one top rule: the line on the left, the links flush right with no dividers.
- The page ground is plain Paper: no grain or texture.
