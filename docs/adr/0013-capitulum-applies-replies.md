# 0013. The Capitulum Applies Replies

## Status

Accepted, 2026-12-02

## Context

Every floret reply can carry storage, timer changes, sends, and log lines, and PROTOCOL.md 5.2 fixes the order they apply in. If the loop (CP4) parsed replies itself, the rules for storage, timers, and send targets would be split between two packages, and the order could drift. Cancelled timers are a second problem: the event queue cannot remove an event once it is pushed (ADR 0005).

## Decision

The capitulum applies every reply and returns `Effects` to the CP9 handler (`internal/lockstep`), which the loop calls for each event as a `sim.Handler`. It first checks every send target, so a bad reply changes nothing. Then it merges `store`, cancels timers, and sets timers, in that order. `Effects` lists the timers to schedule, the sends for the simulated network, and the log lines, each in the order the floret listed them. It also carries the event that was sent and the reply that came back, which the handler writes to the trace (ADR 0014).

Every timer that is set gets a new generation number from one counter that only goes up, in event order, so it is deterministic. The handler schedules a timer event with its node, id, time, and generation. When the event pops, the handler calls `FireTimer`. If that generation is no longer the current one, because the timer was cancelled, replaced, or wiped by a crash, nothing is sent.

Sending to yourself, or to a name that is neither a node nor a registered client, is an error, as PROTOCOL.md section 8 says. The workload registers client names with `AddClients`.

## Consequences

The loop never parses a reply, and the 5.2 order lives in one place, but the handler must schedule exactly what `Effects` lists and must call `FireTimer` for every timer event, even ones that turn out to be dead.
