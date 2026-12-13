# 0032. Linearizability checker

## Status

Accepted, 2026-12-12

## Context

CP21 adds a stronger checker for the key-value store, using [Porcupine](https://github.com/anishathalye/porcupine). The build guide asks how to describe the store as a Porcupine model, how unknown outcomes map onto it, and whether to check all keys together or one at a time.

HK asked whether CP21 is still needed, since the acked-writes checker (ADR 0024) checks every read and already fails both planted bugs in `examples/kv`. ADR 0024 lists what it misses: a lost write that no later get reads, a get with no acked put before it, and reads that go backwards while a put is still in flight. A floret nobody planted a bug in, such as a classmate's, can break any of these.

## Decision

**The model.** One key is one register: a value, or none. A put sets it; a get must return it. The state is a small comparable struct, so Porcupine's default equality works.

**One key at a time.** Linearizability is local: a history is linearizable exactly when each key's part is. `check.Linearizable` splits the history by key and calls Porcupine on each, in sorted key order, so it knows which key failed and gives the same report every time. That report goes into a `.pappus`.

**Mapping the history** (ADR 0021):

- An ok put happened between its start and end. An unknown put may take effect at any time after it starts, so its end is infinite. A failed put never happened and is left out.
- An ok get read its value at an instant between its start and end. A get that did not end ok read nothing and is left out.
- Requests at the same virtual time overlap, since the history does not say which came first. One exception: a client sends its next request when its last one finishes, often at the same microsecond (ADR 0022). When those two are the only events on the key at that time, the next request comes after the last. Times are doubled so it can start half a step later. Without this, Porcupine may swap a client's own two puts, which hid a real stale read in testing. With any other event at that time, the tie stays an overlap, so no request is ever put in an order the history does not show.

**Reports.** A violation names the key, how many requests it has, and where the longest order Porcupine found stops: of the requests left out, the one that ended first. Its time, for the `.pappus`, is that request's end.

```
key "k4": no single order of its 45 requests fits one copy of the data; the longest stops before get by c3 (req 35) at 2143922-2179439, which returned "c3-25"
```

**Timeout.** Porcupine may search each key for up to 30 seconds. One key of a 200-request run is a few dozen requests and takes milliseconds. A key it cannot decide is reported as a violation that says so, so the run gets looked at.

**Turned on by name.** `checkers: [linearizability]` in `diaspore.yaml`, with or without `acked-writes`. `check.Violation` is now an interface, a line of text and a time, so both checkers fit one result type. `run.Seed` no longer refuses any part of a config. `examples/kv/diaspore.yaml` runs both checkers.

**Measured.** 500 seeds of each setup, three clients, 100 requests each:

| Floret and faults | Both fail | Only linearizability | Only acked-writes |
|---|---:|---:|---:|
| Correct floret, every fault: delay, drop, duplicate, crash | 0 | 0 | 0 |
| `flush`, crashes of n1 every 1s-4s | 10 | 0 | 0 |
| `stale-reads`, one message in ten delayed 50-150 ms | 295 | 74 | 0 |
| `flush`, every fault | 132 | 2 | 0 |

No false alarms, every run acked-writes fails also fails linearizability, and linearizability finds 76 more failing runs. For the stale-reads bug that is 25% more seeds. Over 1,000 seeds of the kv example on 8 workers, adding it cost 126.0 against 122.9 seeds per second, within noise.

## Consequences

CP21 keeps the must-have from the plan and README, closes the three gaps ADR 0024 names, and gives the report a measured comparison of the two checkers. Acked-writes stays: its message names the exact acked put a get missed, which is easier to read than "no order fits". The tie rule is conservative: when two clients' requests meet at one microsecond, a client's own back-to-back requests may still be treated as overlapping, which can hide a violation but never invents one. An undecided key flags a run as failing without proof; none occurred in testing.
