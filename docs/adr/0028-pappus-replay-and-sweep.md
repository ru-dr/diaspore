# 0028. .pappus, replay, and the first sweep

## Status

Accepted, 2026-12-12

## Context

CP19 ties the pieces together: sweep seeds until the planted bug shows, save the failing run, and replay it. The build guide asks three things first: what a `.pappus` must hold to stand alone, whether replay warns or refuses when a floret program changed, and whether a sweep stops at the first failure or collects them all. ADR 0019 left `.pappus` files for runs that fail on their own, such as a floret that crashes or hangs, to this checkpoint.

## Decision

**The file.** A `.pappus` is indented JSON. It follows the build guide's Appendix A, with `dir` added and `nodes` replaced by `programs`, so a command with a script argument has both files hashed:

| Field | What it holds |
|---|---|
| `pappus` | Format version, 1 |
| `diaspore`, `protocol` | The Diaspore version that found the failure, and the protocol version |
| `seed` | The master seed |
| `dir` | The config's folder, relative to where the sweep ran, such as `examples/kv`. Floret commands start there. |
| `config` | The full config as loaded, so the file needs no `diaspore.yaml` beside it |
| `programs` | A sha256 of every file the floret command names: the program, found as the OS finds it, and any argument that is a file, such as `ring.js` |
| `trace_hash` | The trace hash the run must give again |
| `failure` | The checker's name, or `run` for a run that failed on its own; the virtual time; the first violation as text; and how many violations there were |

It holds no wall-clock time, so the same failure always writes the same bytes, on any machine. `internal/pappus` reads it strictly: another format version or an unknown field is refused, so a newer file is never replayed as something else.

**What counts as failing.** A seed fails when a checker finds a violation (`run.Result.Failed()`), or when the run itself errors before its checkers can run. Both get a `.pappus`, and replay reproduces both, since the trace hash covers the run up to where it stopped.

**Replay.** `diaspore replay [-dir folder] [-out folder] file.pappus` runs the seed with the config from the file, writes the same outputs as `diaspore run`, and compares the trace hash. Floret commands start in `dir`, taken from the working directory, so a replay from the repo root of any checkout finds `examples/kv`; `-dir` points somewhere else. Exit 0 means the same trace, so the failure came back; 1 means a different trace; 2 means trouble, such as an unreadable file or a missing program.

When a program's hash, the Diaspore version, or the protocol version differs, replay **warns and still runs**. Replaying a fixed floret to watch the bug go away is a normal use, and the hash comparison already says whether the run is the same.

**The sweep.** `diaspore dandelion -seeds 1-500 [-config] [-workers] [-out] [-first]` runs every seed and **collects every failure** by default, since how many seeds fail, and which, is the result the report needs. `-first` stops handing out seeds after the first failure. It writes `seed-<n>.pappus` for each failing seed and `sweep.json` with the sweep metrics (ADR 0027) into `runs/dandelion-<seeds>/`, prints the first ten failures, and exits 1 when any seed failed. It hashes the floret programs before it starts, so a missing floret stops the sweep at once instead of failing every seed.

**The example.** `examples/kv/diaspore.yaml` now crashes the primary, `n1`, every 1s-4s, with restarts after 100ms-1s. The flush bug needs a crash within 50 ms of an ack, and the 200 requests take about 3 seconds, so about one seed in eight shows it: seeds 1 to 500 gave 61 failing seeds.

## Consequences

Handing someone a `.pappus` hands them the failure, as long as they have the same floret programs, and the hashes say when they don't. Relative `dir` makes the file portable between checkouts but means a replay must start from the same place in the tree, or pass `-dir`. Collecting every failure costs a full sweep even when one seed would do, which `-first` avoids. A changed floret is only warned about, so a user can replay a stale `.pappus` against new code and get a different trace; replay then prints both hashes and exits 1.
