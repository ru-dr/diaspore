# kv: a replicated key-value floret with planted bugs

The target Diaspore is meant to find bugs in. It is a three-node key-value store in Go that speaks the raw protocol (PROTOCOL.md) with no SDK, and imports nothing from Diaspore. Clients send it the `put` and `get` requests in ADR 0021. The design and the bugs are in ADR 0023.

## How it works

- The first node name in sorted order (`n1`) is the primary. There is no election, so every node works it out from `init`.
- A client can send to any node. A node that is not the primary forwards the request to the primary, and the primary answers the client directly.
- The primary applies a put, sends `replicate` to each follower, and answers `put_ok` once a majority of nodes hold the write, counting itself: one follower out of three. Followers save the write to `store` before they confirm.
- The primary answers every `get` from its own copy.
- The primary applies each put once. Clients number their requests upward and send one at a time, so a put numbered no higher than the last one applied for that client is a duplicate or a late copy, and the primary skips it. The last number per client is saved in `store` under `_req/<client>`, so a crash does not forget it. Client keys must not start with `_req/`.

## The planted bugs

Pick one with `-bug`. Only one is ever on.

| `-bug` | What is wrong | What it takes to show |
|---|---|---|
| `flush` (default) | The primary acks writes it has not saved yet | A primary crash within 50 ms of an ack |
| `stale-reads` | Followers answer gets from their own copy | A slow `replicate` to the follower a client reads from |
| `none` | Nothing planted | |

### flush: lost acked writes

The primary keeps new writes in memory and saves them to `store` only when its `flush` timer fires, 50 ms after the first unsaved write. A follower usually confirms well before then, so the client gets `put_ok` for a write the primary has not saved. If the primary crashes in that window, it restarts without the write, and since gets go to the primary, the acked write is gone.

### stale-reads: reads from a replica that is behind

A follower answers a get from its own copy and does not forward it. The primary acks a put once one follower confirms, so the other follower may not have the write yet. A client that hears `put_ok` and then reads from that follower gets the old value. Usually the follower gets the write a moment later, so the read is only late. But a follower applies replicates in the order they arrive, so a slow, older replicate can overwrite a newer value, and the follower keeps returning the older one until the next write to that key.

It needs no crash. It needs one `replicate` to be slower than the round trip to the other follower plus the client's next request. With only the 1-20 ms base delay it happens in about a third of seeds (176 of 500 in E1), mostly caught by `linearizability`. With one message in ten delayed 50-150 ms it happens in about 95% of seeds.

With `-bug none`, the primary saves each write in the same reply that sends it to the followers, before any follower can confirm, and every get goes to the primary.

### The same bugs in real systems

The design is ordinary primary-backup replication, as in MySQL, PostgreSQL, Redis, and MongoDB with one primary and replicas. Acking after a majority is what MongoDB's `writeConcern: majority` and MySQL's semi-sync replication do. Real systems also elect a new primary when the old one dies, which this floret does not.

Both bugs are settings real systems offer on purpose, trading safety for speed. They become bugs when a system makes that trade while promising it doesn't.

| Bug here | Real counterpart | What can go wrong |
|---|---|---|
| `flush` | Redis `appendfsync everysec`, PostgreSQL `synchronous_commit = off`, MongoDB writes with `j: false` | The write is acked before it reaches disk, so a crash loses the last moments of acked writes |
| `stale-reads` | Reading from MySQL or PostgreSQL replicas, MongoDB `readPreference: secondary` | A replica behind the primary returns an old value. A user saves a change, refreshes, and sees the old version. |

`stale-reads` has also shipped as a real bug. Jepsen's 2014 tests of etcd and Consul found stale reads from nodes that answered reads locally, and both projects changed how their consistent reads work afterwards.

## Run it

```bash
cd examples/kv
go build -o kvnode .
cd ../..
diaspore run -config examples/kv/diaspore.yaml -seed 1
```

The config runs the `acked-writes` checker (ADR 0024) and the `linearizability` checker (ADR 0032), and `diaspore run` exits 1 when either finds a violation. It crashes the primary every 1s-4s, so the flush bug shows in about one seed in eight. Sweep for it, then replay one:

```bash
diaspore dandelion -config examples/kv/diaspore.yaml -seeds 1-500
diaspore replay runs/dandelion-1-500/seed-1.pappus
```

## Tests

- `examples/kv/main_test.go` runs the real binary under the lockstep driver, with crashes and slow links set up by hand:
  - with no faults, every write reads back from any node, under every `-bug`
  - flush: a crash before the flush loses an acked write, and a crash after it does not. The other modes never lose one.
  - stale-reads: with messages to n3 slowed down, a get from n3 after the ack misses the write. The other modes read it.
  - a duplicated confirmation answers a put only once
- In `internal/run`:
  - `TestKVNodeFaultFree` runs the full workload with no faults over several seeds, for `flush` and `none`. Every request ends `ok`, and with one client every get returns the last put.
  - `TestKVNodeStaleReads` runs one client with occasional slow messages. `stale-reads` gives stale reads and `none` gives none.
  - `TestKVNodeSameSeedSameRun` runs one seed five times and checks the history and trace hash do not change. It stands in for `check-determinism` until CP12.

## Known limits

- A follower's copy can hold an older value, because `replicate` messages can arrive out of order. Only the stale-reads bug reads it.
- The primary never recovers missing writes from the followers after a restart. Fixing that is a different design. `-bug none` only removes the planted bugs.
- If the primary is down, requests to it, or forwarded to it, get no answer and the client times out.
