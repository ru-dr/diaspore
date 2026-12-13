# 0023. Example Key-Value Floret and Its Planted Bugs

## Status

Accepted, 2026-12-12 (proposed 2026-12-11). Merged in #46.

## Context

CP17 needs a real system for Diaspore to test: a small replicated key-value floret in Go that speaks the raw protocol with no SDK, and that has one known bug which only shows up under a crash plus unlucky timing. The build guide asks three things first: the replication design in three sentences, which bug to plant, and how each floret knows which one is the primary. ADR 0021 left replication and finding the primary to CP17. ADR 0022 says clients send to any node, so a floret must accept requests that are not sent to the primary.

## Decision

The floret is `examples/kv`. It imports nothing from `internal/`, and it keeps its own copy of the ADR 0021 shapes.

Replication, in three sentences: the first node name in sorted order is the primary, and the other nodes forward every client request to it. The primary applies a put, sends it to every follower, and answers `put_ok` once a majority of nodes, counting itself, hold the write. The primary answers every get from its own copy.

Each floret finds the primary by sorting its own name and `peers` from `init`. There is no election and nothing in `diaspore.yaml`, so a run with the primary down cannot make progress. Confirmations are counted once per follower, so a duplicated message does not count twice. A put is matched by the client's name and `req`, so a late confirmation for a put from before a crash finds nothing waiting. The primary applies each put once: since clients number requests upward and send one at a time (ADR 0022), a put numbered no higher than the client's last applied put is a duplicate or a late copy and is skipped. Applying it again could bring back a value a newer put replaced. The last number per client is saved in `store` with the write, under `_req/<client>`, so it survives a crash.

There are two planted bugs, picked with the `-bug` flag, so one design can show two kinds of failure. Only one is on at a time.

- `-bug flush`, the default, loses acked writes. The primary keeps writes in memory and saves them to `store` only when a 50 ms `flush` timer fires, but it answers `put_ok` as soon as a follower confirms, which usually takes less time. A crash of the primary between the ack and the flush loses an acked write, because it restarts from `stored` and gets go only to the primary.
- `-bug stale-reads` gives stale reads. Followers answer gets from their own copy and do not forward them. The primary acks after one follower, so the other may not have the write yet, and a client can read an old value after its put was acked. No write is lost, only read late. It needs no crash, only a slow `replicate`.
- `-bug none` saves each write in the same reply that sends it to the followers, and sends every get to the primary.

## Consequences

Both bugs need unlucky timing, so most seeds miss them, which is what a seed sweep is for. The flush bug needs a primary crash within 50 ms after an ack. The stale-reads bug needs one `replicate` to be slower than several other messages put together, which the base 1-20 ms delay almost never gives, but an occasional delay fault does. `-bug none` gives the same system without either bug, so a clean sweep can show the checkers do not raise false alarms.

Until crash schedules exist (CP15), only tests that schedule crashes by hand can show the flush bug, and `examples/kv/diaspore.yaml` leaves its crash rule commented out. Followers' copies can be out of date, since `replicate` messages may arrive out of order, and the primary never recovers from the followers. Apart from the stale-reads bug, neither changes an answer, but the floret is only a target, not a model of a good store.
