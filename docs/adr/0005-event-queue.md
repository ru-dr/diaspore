# 0005. Event queue

## Status

Accepted, 2026-11-15

## Context

Events are created out of order, but they must happen in time order. Two events can also have the same time, for example a timer and a message both at 1250. A heap does not keep equal items in any fixed order, so without a rule, which one comes out first depends on the heap's internal layout. The same seed could then give a different run and a different trace hash.

## Decision

The queue is a min-heap built on container/heap. It orders events by their Time field, and events with the same time come out in the order they were pushed. To do this, the queue stamps each event with a counter when it is pushed and compares that counter only when the times are equal.

The time comes from the event itself, because Diaspore sets it. The queue only reads it and never changes it.

The queue holds its own event type, `sim.Event`. Each event is one action Diaspore must do at a virtual time, and its Kind says which: Message (a message to a floret or client), Timer (a floret's timer), Crash, or Start (the first start or a restart). Each kind's own data sits in its own struct, and events are built with one New function per kind. The protocol line a floret sees is built when the event pops, so a restart's init carries the stored data as it is at that moment. Delay, drop, and duplicate need no kind of their own, because they decide when, and whether, a Message event is pushed. The protocol types cannot go in the queue: they do not say which floret an event is for, Crash has no protocol message at all, and sim is kept free of protocol types so the loop can be tested on its own. Both share the time type from internal/vtime.

Events are stored as values, so changing an event after pushing it does not change the queue. Popping or peeking an empty queue returns false instead of panicking or returning an error, because an empty queue is a normal way for a run to end.

The queue does not refuse events in the past. The loop owns the clock, so that check belongs there (CP4).

## Consequences

Same-time events always come out in the same order, so runs stay deterministic. This also answers the CP10 question: a timer and a message at the same time come out in the order they were scheduled.

The tie-break rule can never change, because traces and .pappus files depend on it. Events cannot be removed once pushed, so canceling a timer (CP10) has to skip it when it pops instead of removing it from the queue. A Timer event carries a Gen, which is compared with a timer table when it pops; cancelling, replacing, or crashing changes the table, so old Timer events are skipped. Client timeouts added `EventClientTimeout` in CP16 (ADR 0022). Partitions (CP15) may add a kind when that checkpoint decides how they work.
