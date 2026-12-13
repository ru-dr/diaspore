# 0019. Running one seed

## Status

Accepted, 2026-12-11 (proposed 2026-12-10). Merged in #37.

## Context

CP13 is done when `diaspore run` reads everything it needs from `diaspore.yaml`. Building a run means wiring the seed, the network, the capitulum, the lockstep driver, the trace, and the loop together. `run`, `replay`, `check-determinism`, `dandelion`, and the CP24 workers all need that same wiring, so it cannot live inside one command.

## Decision

internal/run has one entry point, `run.Seed(cfg, seed, options)`, which every command uses. It starts every node at virtual time 0, runs until the queue is empty or `run.duration` has passed, closes every floret, and returns the loop's result, the driver's counts, and the trace hash. Options say where the trace and each floret's stderr go; with none, the trace is hashed and not kept.

Florets run with the config file's folder as their working directory, so relative paths in their arguments work from anywhere. The watchdog limit comes from `nodes.timeout`.

`run.Seed` refuses, with an error naming the checkpoint, any part of a config that is not built yet: checkers (CP18, CP21) and crash rules (CP15). A workload runs since CP16 (ADR 0022), and `diaspore run` then also writes `history.jsonl`. A run never silently skips part of its config.

`diaspore run -seed <n> [-config diaspore.yaml] [-out runs/seed-<n>]` writes `trace.jsonl` and `stderr/<node>.log` into the output folder and prints how the run ended and the trace hash. The seed is required. Exit codes: 0 for a finished run, 1 for a run or config error, 2 for bad usage. `diaspore version` and plain `diaspore` draw the seed from docs/assets/mark-color.svg in the seed gradient, beside the name and version, as the brand guide's Terminal section describes; `diaspore help` and every other command print only the name. The CLI uses Go's flag package, so it needs no dependency; cmd/diaspore/main.go dispatches subcommands, and CP12 and CP19 add theirs there.

## Consequences

Every command runs a seed the same way, so `replay` and `check-determinism` compare like with like. A config written for later checkpoints fails clearly today instead of running a different simulation than it describes. The flag package means single-dash flags and no subcommand help beyond `-h`, which is enough for four commands.
