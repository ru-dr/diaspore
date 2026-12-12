# 0021. Client Request, Reply, and History Formats

## Status

Accepted, 2026-12-11 (proposed 2026-12-10). Merged in #40.

## Context

The workload (CP16), the key-value floret (CP17), and both checkers (CP18, CP21) need the same two shapes: the body a client sends to a floret and gets back, and one line of `history.jsonl`. PROTOCOL.md leaves the body "up to the florets and the workload", and its example has `put` and `put_ok` but no `get`, no error, and no way to match a reply to its request. design.md section 8 says only that the history records every request, every reply, and when each happened. Without one shape, each checkpoint would invent its own, and the checkers could not be tested on hand-written histories until the workload exists.

## Decision

Clients do two operations, `put` and `get`. Keys and values are strings, the same as `store`.

A request is the `body` of a `message` event from a client:

- `{"op":"put","req":7,"key":"x","value":"5"}`
- `{"op":"get","req":8,"key":"x"}`

`req` is a counter per client that starts at 1, so a client name and a `req` name one request in a run.

A reply is a `send` from a floret to that client, and it repeats the `req`:

- `{"op":"put_ok","req":7}`
- `{"op":"get_ok","req":8,"value":"5"}`. A key with no value has no `value` field.
- `{"op":"error","req":7,"reason":"not primary"}`. A floret sends `error` only when the operation did not happen and never will. When it cannot be sure, it sends nothing, and the client times out.

Replies reach the workload through the lockstep driver's `OnClient` hook (CP9). The client matches a reply to its request by `req`. A reply for a request that already finished, such as a late or duplicated one, is ignored and not recorded.

The history has one JSON line per request:

`{"client":"c1","node":"n1","req":7,"op":"put","key":"x","value":"5","start":1250,"end":21250,"outcome":"ok"}`

`node` is the floret the request was sent to. `start` is the virtual time the client sent it, and `end` is the virtual time of the reply or of the timeout. `outcome` is `ok` for `put_ok` or `get_ok`, `fail` for `error`, and `unknown` for a timeout. `value` is the value written by a put, or the value read by a get; it is `null` for a get that found nothing or did not end `ok`. A line is written when its request finishes, in event order, so the same seed gives the same file.

An `unknown` operation may or may not have happened, at any time after `start` (design.md section 8). Checkers must allow both. For Porcupine this means its end time is infinite.

The Go types live in `internal/workload/history.go`, and a test checks them against the examples above. The timeout, retries, and how clients pick keys, values, and nodes are left to CP16. How the florets replicate and find the primary is left to CP17.

## Consequences

The checkers can be built and tested on hand-written histories now, before the workload runs. A floret that cannot tell whether a write happened has a safe answer: say nothing. Keeping values as strings means a floret can store them as they arrive.

The format is part of every `history.jsonl` and every `.pappus` replay, so changing it later breaks old runs. The key-value floret speaks raw JSON with no SDK, so it keeps its own copy of these shapes instead of importing the Go types, and the two must be kept in step by hand.
