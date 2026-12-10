# 0016. The Second Floret Is JavaScript, With No Sandbox

## Status

Accepted, 2026-12-09

## Context

CP22 has to prove the protocol works outside Go with one small floret in a second language. The open choice in design.md section 17 was Python or JavaScript. Each has determinism traps: Python randomizes string hashing per process, and JavaScript's `Math.random` can't be seeded. Both can read the real clock or do work after the reply. The build guide also asks how Diaspore sets up a floret's environment to avoid those traps.

## Decision

The second floret is JavaScript, in `examples/ring-js`. Node is already on every GitHub runner, so CI needs no extra setup, and the E4 experiment had already measured a JavaScript floret over the real stack. It speaks the same messages as the Go ring, so the two run in one cluster.

Diaspore does not sandbox florets or change their environment. A floret takes its randomness from `rand_seed` in `init` and its time from each event, and does all its work before it writes the reply. The example's README lists the JavaScript traps. `check-determinism` (CP12) catches a floret that breaks the rules, which matches design.md section 12.

## Consequences

The CI job adds no setup step and runs the mixed ring on Linux, macOS, and Windows, but it uses whatever Node version the runner image ships. A floret author can still break determinism by accident, and nothing stops it up front. Only the check after the fact catches it.
