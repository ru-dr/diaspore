# 0022. check-determinism

## Status

Accepted, 2026-12-12

## Context

CP12 adds `diaspore check-determinism -seed <n>`: run one seed twice and compare. The build guide asks three things first: report only "different" or point at the first line that differs, which exit code means "not deterministic", and the `flag` package or a CLI library. The CLI, `diaspore run`, and `run.Seed` already exist (ADR 0019), so this ADR covers only the new command.

## Decision

**Running.** Both runs go through `run.Seed`, the same wiring as `diaspore run`, so the check tests what a real run does, network delays and faults included. Each run writes its trace with `trace.Create`. The two runs are sequential, never in parallel, so they can't affect each other.

**Report.** When the two trace hashes match, it prints one line with the seed, the event count, and the hash. When they differ, it prints both hashes, the number of the first trace line that differs, the column of the first byte that differs, and both versions of that line. A long line is shown as 400 bytes around that column. Both trace files are kept and their folder is printed, so the whole run can be read. When they match, the temporary folder is deleted. `-keep <dir>` keeps the traces in a chosen folder either way.

**Exit codes**, the same convention as `diff` and `cmp`: 0 means the traces are identical, 1 means they differ, 2 means trouble, such as bad flags, a bad config, or a run that failed. This differs from `diaspore run`, where 1 is a failed run, on purpose: a script or CI job must be able to tell "not deterministic" apart from "could not check".

**Flags.** The `flag` package, as ADR 0019 chose: `-seed` (required), `-config` (default `diaspore.yaml`), and `-keep`.

## Consequences

A nondeterministic floret is caught with a pointer to the exact step, which is usually enough to find the bug. The `testdata/clock-reader` floret proves it in a test. CI runs the check on the JavaScript ring on every commit.

Two runs can only show that a floret is nondeterministic, never that it is deterministic: a floret that misbehaves only rarely can match twice. The comparison is only as good as the trace, which leaves out wall-clock time and stderr (ADR 0014). Whatever `run.Seed` refuses today (crash schedules, workload, checkers), check-determinism refuses too, and it picks each one up as soon as `run.Seed` does.
