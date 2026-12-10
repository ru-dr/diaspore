# Diaspore Atlas

An interactive whiteboard map of every Diaspore component. Click a box to see what it takes, what
it gives, what it uses, its code, and an input and output example.

Live at <https://ru-dr.github.io/diaspore/atlas/>. It is a plain static page inside the Next.js
site in [`site/`](../../README.md): Next copies `public/` into the export as is, so the Atlas
needs no build step of its own. The `Pages` workflow deploys the whole site whenever `site/` or
`docs/assets/` changes on `main`.

## Editing

- All content (positions, text, code, links) is in [`data.js`](data.js). `index.html` only draws it.
- `code.real: true` means the snippet is copied from `main`. Update it when that code changes.
  Everything else is a proposed sketch and is labelled as one on the page.
- The **Play tour** walkthrough is the `TOUR` list at the end of `data.js`: one step per feature, in run order, with the links to highlight (`via`) and the narration.
- **Layout** arranges whole zones to fit the screen (`LAYOUTS` in `index.html`: wide, square, tall; Auto picks the closest shape). Positions in `data.js` only set how boxes sit inside their zone.
- `GROUPS` in `data.js` draws outer frames around neighbouring zones (Setup, Diaspore core, Florets and protocol, Results). Members must sit next to each other in every layout.
- Styling follows [`site/DESIGN.md`](../../DESIGN.md): zones and frames are neutral (paper and card with `line` borders), and the only colour on the board is the small status dot (seed green for built, seed amber for being designed, an outline for planned).
- Links marked `main: 1` are drawn by default. The rest appear when a connected box is selected or
  "All links" is on.

## Preview locally

The logo files are copied in from `docs/assets` by the site's `brand` script, which `npm run dev`
and `npm run build` run first:

```sh
cd site
npm install
npm run dev        # then open http://localhost:3000/atlas/
```

`site/public/atlas/assets/` is ignored by Git.
