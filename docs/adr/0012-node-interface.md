# 0012. Node Interface Between the Loop and a Floret

## Status

Accepted, 2026-12-02

## Context

The loop (CP4) has to start florets, hand them events, crash them and stop them. If it talked to OS processes directly, every test of the loop would need real processes, and a second way of driving florets, such as the interception mode in the build guide, would mean changing the loop.

## Decision

Florets are reached only through a small interface in `internal/capitulum`. The loop never calls it directly: it calls the CP9 handler in `internal/lockstep`, which calls the capitulum, which calls a `Node`:

- `SendInit` starts or restarts a floret with an `init` event and returns its reply.
- `Send` hands it one `message` or `timer` event and returns its reply.
- `Kill` crashes it at once.
- `Close` stops it at the end of a run.

The CP8 process driver satisfies this interface as it is. The capitulum gets a launcher function and calls it on every start, so a restart always gets a fresh floret, as ADR 0010 requires.

The capitulum builds each `init` itself. Peers are the other nodes in a fixed order, never the node itself. The `rand_seed` comes from the seed stream `floret/<name>` (ADR 0004), masked to 2^53 - 1 (ADR 0009), and is drawn again on every start.

## Consequences

The loop and the capitulum can be tested with fake in-memory florets, and a new driver only has to implement four methods, but every driver must keep the one-event, one-reply rule, and a new kind of event needs only a new type that implements `protocol.Event`, which `Send` takes.
