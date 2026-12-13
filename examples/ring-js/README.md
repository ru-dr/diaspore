# ring-js: a floret in JavaScript

A tiny floret written outside Go, to show the protocol works in any language. It speaks raw JSON lines on stdin and stdout, with no SDK and no packages.

It behaves exactly like the Go test floret `testdata/ring`:
- Every node sorts all the names, and sends to the one after itself.
- The first node sets a timer, and when that fires it sends `{"hop": 1}`.
- Each node logs `hop=k` and passes `k+1` along, until `k` reaches the hop limit.

Because the two speak the same messages, Go and JavaScript nodes can share one ring.

## Run it

It needs Node 18 or later.

```bash
node examples/ring-js/ring.js 9
```

The argument is the hop limit (default 9). On its own it waits for events on stdin, so it's normally started by Diaspore.

`diaspore.yaml` here runs three of them. To check they're deterministic, from the repo root:

```bash
go run ./cmd/diaspore check-determinism -seed 42 -config examples/ring-js/diaspore.yaml
```

## Tests

- `TestMixedLanguageRing` in `internal/lockstep` runs a ring of four: n1 and n3 in Go, n2 and n4 in JavaScript.
  - It checks every hop lands at the virtual time worked out on paper.
  - It checks five runs of the same seed produce identical logs.
- The test skips when Node isn't installed, but fails in CI, so CI always runs the mixed cluster.
- `TestRingJSPassesCheckDeterminism` in `cmd/diaspore` runs `check-determinism` on this folder's `diaspore.yaml`, and CI runs the same command on every commit.

## Determinism traps in JavaScript

Diaspore doesn't sandbox a floret (ADR 0016). A JavaScript floret stays deterministic by avoiding these:

| Trap | Why it breaks replay | What to do instead |
|---|---|---|
| `Math.random()` | It can't be seeded, so every run differs | Seed your own small generator from `rand_seed` in `init` |
| `Date.now()`, `new Date()`, `performance.now()` | They read the real clock | Use `time` from the event |
| `setTimeout`, `setInterval`, promises that resolve later | Work happens after the reply, outside lockstep | Do everything before writing the reply. Use `set_timers` for anything later. |
| Numbers above 2^53 | They lose precision | The protocol already caps integers at 2^53 - 1 |
| Network, files, environment variables | They differ between machines and runs | Keep state in `store`, and take everything else from events |

`check-determinism` (CP12) runs a seed twice and points at the first difference, which catches any slip.
