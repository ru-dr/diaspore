# 0022. Workload

## Status

Accepted, 2026-12-12 (proposed 2026-12-10). Merged in #42.

## Context

CP16 adds the clients that send requests to the florets and record what happened, in the shapes ADR 0021 fixes. The build guide asks three things first: what one history entry is, when a client gives up and what it records then, and how clients pick keys and values from the seed. The config gives only `workload.clients` and `workload.ops` (ADR 0017), and does not say whether `ops` counts per client or for the whole run.

## Decision

The workload lives in `internal/workload`. There are `clients` clients, named `c1` to `cN`. Each is closed-loop: it has at most one request waiting, and sends its next one as soon as the last one finishes. `ops` is the number of requests in the whole run, shared by all clients, so adding clients does not make a run bigger. Every client sends its first request at time 0, after the nodes' Start events.

Each client draws from its own seed stream, `client/<name>` (ADR 0004), in a fixed order: put or get, half and half; a key from `k1` to `k5`; and a node to send to, any node equally likely. Few keys means clients often touch the same key, which is where bugs show. Every put writes a value no other put writes, `<client>-<req>`, such as `c1-7`, so a checker can tell exactly which put a read saw.

A request goes out through the lockstep driver's `Send`, the same path node messages take, so the network's delays, drops, and duplicates apply to clients too, and every fault on a request gets its trace line (ADR 0018). A dropped request just ends as `unknown`. Replies reach the workload through the driver's `OnClient` hook. The first requests are sent before the first event, so their fault lines carry step 0.

A client gives up after a timeout of 1 second of virtual time, a constant for now. The timeout is a new event kind, `EventClientTimeout`, which carries the request's `req` and which lockstep hands to `OnClient`. When it pops, a request still waiting ends as `unknown`. A request that already finished ignores it, since events cannot be removed from the queue (ADR 0005). A reply that arrives at exactly the timeout's time comes too late: the timeout was queued first, so it pops first.

A reply that names the wrong operation, such as `put_ok` for a get, or that is not valid JSON, stops the run with an error naming the floret. When the run ends, every request still waiting is recorded as `unknown`, with `end` set to the end of the run, in client order. So every request sent gets exactly one history line.

## Consequences

Each seed gives one fixed history, and adding a client changes no other client's requests. Recording waiting requests at the end means a write that may have happened is never missing from the history. Closed-loop clients never pile up requests, so a slow or dead node slows its clients instead of flooding the queue.

The timeout is the same for every run until it becomes a config field. Since `ops` is shared, how many requests each client sends depends on how fast its replies come back. A floret must accept that clients send to any node, including one that is not the primary.
