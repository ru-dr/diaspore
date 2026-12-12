# 0020. Main Loop

## Status

Accepted, 2026-12-10. Records the loop merged in #29.

## Context

The queue (ADR 0005) hands back the earliest event, and the clock (ADR 0003) only moves forward, but something has to join them: pop an event, move the clock to it, do its work, and repeat. ADR 0005 also leaves the check for events in the past to the loop. The loop must stay free of florets, the network, and the protocol, so it can be tested on its own, and so the capitulum (ADR 0013) and the simulated network (CP6) can plug in without the loop importing them.

## Decision

`sim.New(limit)` makes a `Sim` that owns the clock and the queue. `Schedule` is the only way to add an event. It refuses an event with no kind (`ErrNoKind`) and an event before the current time (`ErrPast`). An event at the current time is allowed, so a handler can schedule work for now.

`Run(h)` peeks at the earliest event. It stops if the queue is empty, or if that event is after the time limit; an event exactly at the limit still runs. Otherwise it pops the event, moves the clock to its time, and calls the handler. The handler is a plain function, `func(*Sim, Event) error`, that may read `Now` and call `Schedule`. If it returns an error, the run stops and hands the error back. `Run` returns a `Result` with the reason it stopped (queue empty, time limit, or error), the time of the last event it handled, and how many events it handled. An event that fails still counts as handled.

The loop does not schedule anything by itself. Whoever sets up a run must schedule a Start event at time 0 for every node.

## Consequences

The loop is about a hundred lines with no goroutines, and tests can drive it with a fake handler. The work for each kind of event lives in the handler. The real one is the CP9 lockstep driver in `internal/lockstep`, which joins the loop to the capitulum and the network.

The limit is inclusive, and events after it are left in the queue, never handled. Traces, hashes, and `.pappus` replays depend on this, so it cannot change later. A run with no Start events ends at once with "queue empty", which is easy to miss, so the code that sets up a run must schedule them.
