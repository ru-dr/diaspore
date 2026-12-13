# Findings

Seeds that broke a checker, and why.

---

## Index

| ID | Date | Checker | Seed | Status |
|---|---|---|---|---|
| [F-002](#f-002-a-follower-returns-an-older-value-after-a-newer-one-was-acked) | 2026-12-13 | acked-writes, linearizability | 1 | planted |
| [F-001](#f-001-an-acked-write-is-lost-when-the-primary-crashes-before-its-flush) | 2026-12-13 | acked-writes, linearizability | 1 | planted |

<!-- Status is one of: open, fixed, planted. -->

---

## F-002: A follower returns an older value after a newer one was acked

- **Date found:** 2026-12-13, in the E1 sweep (`experiments/REPORT.md`, E1)
- **Seed:** 1 (473 of seeds 1 to 500 fail with this config)
- **Pappus file:** not committed; `diaspore dandelion -config <config below> -seeds 1-500` writes `seed-1.pappus`, trace hash `56660d3e…eb997`
- **Checker:** `acked-writes` (4 violations), `linearizability` (2 keys)
- **Faults active:** base delay 1-20 ms, plus a delay rule: chance 0.1, 50-150 ms
- **Config:** `examples/kv/diaspore.yaml` with `command: [./kvnode, -bug, stale-reads]`, the crash rule replaced by that delay rule

### What happened

c3's put of `k5` = `c3-12` was acked at 522,004 µs. c3's next request, a get of `k5`, went to follower n2 at 526,714 µs and returned the older `c1-5`.

### Trace excerpt

```
{"kind":"delay","time":412459,"node":"n2","from":"n1","arrive":519210,"body":{"op":"replicate","client":"c1","req":5,"key":"k5","value":"c1-5"}}
{"kind":"step","time":500811,"node":"n2","event":{…"op":"replicate","client":"c3","req":12,"key":"k5","value":"c3-12"}},"reply":{…"store":{"k5":"c3-12"}}}
{"kind":"step","time":519210,"node":"n2","event":{…"op":"replicate","client":"c1","req":5,"key":"k5","value":"c1-5"}},…}
{"kind":"step","time":526714,"node":"n2","event":{…"from":"c3","body":{"op":"get","req":13,"key":"k5"}},"reply":{…"op":"get_ok","req":13,"value":"c1-5"}}
```

### Root cause

The planted stale-reads bug: followers answer gets from their own copy. Here the copy was not just behind but rolled back. The replicate for the older `c1-5` was delayed 107 ms and reached n2 after the replicate for `c3-12`. Followers apply replicates in arrival order (`examples/kv/main.go:288-294`), so `c1-5` overwrote `c3-12`.

### Fix

`-bug none`: every get goes to the primary, which always holds the latest acked value.

### Verified

- [x] Replay reproduces the failure before the fix (all 2,470 E1 `.pappus` files replayed to the same hash)
- [x] Seed 1 passes with the fix: `-bug none` under the same faults passes seeds 1 to 500
- [x] A sweep over the same seed range is clean: 0 of 3,000 E1 runs of `-bug none` fail

---

## F-001: An acked write is lost when the primary crashes before its flush

- **Date found:** 2026-12-13, in the E1 sweep (`experiments/REPORT.md`, E1); first seen in CP19 (ADR 0028)
- **Seed:** 1 (62 of seeds 1 to 500 fail with this config)
- **Pappus file:** not committed; `diaspore dandelion -config examples/kv/diaspore.yaml -seeds 1-500` writes `seed-1.pappus`, trace hash `a30bf8b2…ceba47`
- **Checker:** `acked-writes` (1 violation), `linearizability`
- **Faults active:** base delay 1-20 ms; crash n1 every 1-4 s, restart after 100 ms-1 s
- **Config:** `examples/kv/diaspore.yaml` as shipped (`-bug flush`, the default)

### What happened

c2's put of `k4` = `c2-33` was acked at 1,096,516 µs. After n1 restarted, c3's get of `k4` at 2,143,922 µs returned the older `c3-25`.

### Trace excerpt

```
{"kind":"step","time":1079461,"node":"n1","event":{…"op":"put","req":33,"key":"k4","value":"c2-33"}},"reply":{…"set_timers":[{"id":"flush","after":50000}]}}
{"kind":"step","time":1089588,"node":"n1","event":{…"op":"replicated","client":"c2","req":33}},"reply":{"type":"done","send":[{"to":"c2","body":{"op":"put_ok","req":33}}]}}
{"kind":"crash","time":1094744,"node":"n1"}
```

### Root cause

The planted flush bug: the primary acks a put once one follower confirms, but keeps the write in memory until its 50 ms `flush` timer. n1 sent `put_ok` at 1,089,588 µs and crashed at 1,094,744 µs, before the flush due at 1,129,461 µs. It restarted from `store` without `c2-33`. Both followers had saved it, but gets go to the primary, so the acked write was gone.

### Fix

`-bug none`: the primary saves each write in the same reply that sends it to the followers, before any follower can confirm.

### Verified

- [x] Replay reproduces the failure before the fix (all 2,470 E1 `.pappus` files replayed to the same hash)
- [x] Seed 1 passes with the fix: `-bug none` under the same faults passes seeds 1 to 500
- [x] A sweep over the same seed range is clean: 0 of 3,000 E1 runs of `-bug none` fail

---

<!--
Copy this block for each new finding, newest at the top.

## F-001: Short title

- **Date found:**
- **Seed:**
- **Pappus file:**
- **Checker:**
- **Faults active:**
- **Config:**

### What happened

### Trace excerpt

```
```

### Root cause

### Fix

### Verified

- [ ] Replay reproduces the failure before the fix
- [ ] Replay passes after the fix
- [ ] A sweep over the same seed range is clean
-->
