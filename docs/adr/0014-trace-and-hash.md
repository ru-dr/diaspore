# 0014. Trace and hash

## Status

Accepted, 2026-12-10 (proposed 2026-11-23)

## Context

Two runs of the same seed must be provably identical. CP12 compares two traces byte for byte, and CP19 stores a trace hash in every .pappus so a replay can be checked. So the same run must always produce the same bytes, on every OS. That means deciding what one trace line holds, how it turns into bytes, and when the hash is taken.

## Decision

The trace is `trace.jsonl`, one JSON object per line. The loop writes one line per step, after the floret replies. A line holds the step number, the virtual time, the floret, the event Diaspore sent, and the reply it got back:

```json
{"step":3,"time":1250,"node":"n1","event":{"type":"message","time":1250,"from":"c1","body":{"op":"put"}},"reply":{"type":"done","send":[{"to":"n2","body":{"op":"replicate"}}]}}
```

Every line also has a `kind` field, written first. A floret reply is a `step`. A crash is a `crash` line with the step, time, and node, and no event or reply, since nothing was sent: `{"kind":"crash","step":4,"time":2100,"node":"n1"}`. A restart is the `step` for the `init` that follows. A timer that was cancelled before it fired sends nothing, so it has no line. CP6 and CP14 added `delay`, `drop`, `duplicate`, and `lost` lines through the same writer (ADR 0018), so a fault that leaves no step behind still shows up in the trace. Their extra fields, `from`, `rule`, `arrive`, and `body`, are left out of step and crash lines, so those bytes did not change.

Nothing from the real world goes in: no wall-clock times, durations, process IDs, file paths, or stderr output. Those change between runs even when the run itself does not.

The bytes come from encoding/json on Diaspore's own structs. Struct fields always come out in the same order, map keys are sorted, and every number Diaspore writes is an integer, so there is no float formatting to worry about. Message bodies are written as the raw JSON the floret sent, compacted. If a floret breaks the rules and sends different bytes, the trace changes, which is exactly what CP12 should catch. The encoder settings are fixed, with HTML escaping off, and every line ends in `\n` on every OS.

The hash is taken while writing. The writer sends every byte to both the file and a crypto/sha256 hasher through io.MultiWriter, so the file is never read back. The hash is the SHA-256 of the whole file, written as 64 lowercase hex characters. Running `sha256sum trace.jsonl` gives the same value.

The trace lives in internal/trace and imports only protocol and vtime. The CP9 handler in internal/lockstep writes it, because that is where the event and the reply meet: the capitulum hands both back in `Effects`. internal/sim stays free of protocol types. If protocol still imported sim, this would be an import cycle, so it depends on Time living in vtime.

A failed write stops the run with an error. A run with a broken trace cannot be trusted.

## Consequences

Same seed, same trace, same hash, and the hash can be checked with a standard tool. A failing run can be read line by line to see what each floret was sent and what it did.

The line format and encoder settings can never change silently, because every stored .pappus hash depends on them. Changing either one is a breaking change that needs a new ADR. Golden trace files in testdata need a .gitattributes rule so Git on Windows does not turn `\n` into `\r\n`. The trace grows with every step, so very long runs make large files.
