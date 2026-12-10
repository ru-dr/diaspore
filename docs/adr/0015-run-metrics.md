# 0015. Run Metrics Outside the Simulation

## Status

Accepted, 2026-12-09

## Context

Observability is a must-have (CP25), and it has to work on a single run on one machine, not only on the multi-machine sweep. But Diaspore's core must never read the real clock, and anything measured in real time changes from machine to machine. If a timing ever reached the simulation, the same seed could give different runs.

## Decision

`internal/metrics` wraps the CP9 handler. For every event it records how long handling took in real time, grouped by kind. At the end of a run it writes a summary as JSON: events, wall time, events per second, the mean, p50, p95, p99 and max for each kind of event, the final virtual time, and the driver's counts (messages, drops, timers fired and skipped, starts, crashes).

The wrapper sits outside the loop and outside the handler. It only reads the clock around a call that has already been decided, and nothing it measures is passed back to the loop, the capitulum, or a floret.

Sweep metrics (Prometheus on workers and the coordinator, CloudWatch for machines) build on the same summaries in CP25b.

## Consequences

Any run that wraps its handler, the E4 experiment today and `diaspore run` once it exists, can write a metrics file that E4 and the dashboards can read, and determinism is untouched, but the numbers are real-time measurements, so they differ between runs and machines, and they must never be used to make a decision inside a run.
