# 0030. Dandelion across machines: a coordinator and its workers

## Status

Accepted, 2026-12-12

## Context

CP24 spreads a sweep across machines: a coordinator hands out seed ranges to workers, collects the failures, and survives a dead worker. The build guide asks how workers talk to the coordinator, what happens when a worker dies in the middle of a range, how no seed is skipped or counted twice, how a worker checks it has the same Diaspore and florets, where workers run, what to measure, and where scaling stops. design.md section 17 left `net/http` against `net/rpc` and how the processes start open until now. The TA's feedback on the plan pointed out that across machines, seeds per second should be close to linear, and the interesting parts are long-tail seeds and range size.

## Decision

**Starting.** Two commands. `diaspore coordinator -seeds 1-5000 -config diaspore.yaml [-listen :7070] [-range 10] [-lease 30s]` serves the sweep. On each machine, `diaspore worker -coordinator http://host:7070 -config diaspore.yaml [-workers N] [-name host]` joins it. Every machine runs from its own checkout, with the florets built.

**Talking.** JSON over HTTP with `net/http`, four endpoints. HTTP needs nothing beyond the standard library, works through any firewall that allows one port, and can be poked with `curl` when something goes wrong. `net/rpc` is frozen and Go-only.

| Endpoint | Message |
|---|---|
| `GET /v1/job` | The job: Diaspore and protocol versions, the resolved config, the floret programs' hashes, the seeds, the lease length |
| `POST /v1/lease` | A worker asks for seeds and gets a range, "wait", or "done" |
| `POST /v1/heartbeat` | A worker renews its lease; 410 Gone means the lease expired and went to someone else |
| `POST /v1/report` | A worker sends back every seed of a range: trace hash, failure if any, and its metrics |

**Matching.** Before it takes any seeds, a worker checks that its Diaspore version, protocol version, config, and floret program hashes all equal the job's, and refuses to join otherwise. The worker loads **its own copy** of the config and compares it with the job's, so a coordinator can never make a worker run a command its owner did not already set up. Unlike replay (ADR 0028), a mismatch is a refusal: a sweep that mixed floret builds would not be the sweep anyone asked for.

**Ranges and the long tail.** The coordinator hands out small ranges, 10 seeds by default, one at a time as workers ask. A fast worker asks more often, and a slow seed holds up only its own range, so the long tail at the end of a sweep is at most one range per worker. `-range` sets the size, so E3 can measure the trade: smaller ranges spread the tail better and cost more requests.

**A dead worker.** Each range is a lease. A worker renews it every third of the lease length while it runs; a lease not renewed in time expires, and the seeds of that range not yet reported go back out, before any new range. The coordinator checks for expired leases on every request, so no timer goroutine is needed. A worker on each machine can run several seeds at once, each goroutine with its own leases, and a machine that dies stops renewing.

**No seed skipped, none counted twice.** The coordinator records each seed by number the first time it is reported, and the sweep is finished when every seed in the range has a result. A seed reported again, by a worker whose lease expired but which finished anyway, is counted as a duplicate and dropped. Its trace hash is compared with the first one, and a difference is reported as a hash mismatch: the same seed gave two different runs, so a floret or a machine is not deterministic. Each failing seed gets one `.pappus`, written by the coordinator exactly as `diaspore dandelion` writes it.

**Measured.** The coordinator writes the merged `sweep.json` from every worker's seeds, and `coordinator.json` with the cost of handing out work: seeds per second on the coordinator's own clock, from the first lease to the last report, so the workers' clocks never need to agree; leases, reassignments, duplicates, and mismatches; the coordinator's time per lease request; each worker's wait per lease, network included; and leases per worker.

**Trust.** There is no authentication. The coordinator is for a sweep on a network the team controls; anyone who can reach its port can report results. The matching rule above keeps workers safe from a hostile coordinator; nothing keeps a coordinator safe from a hostile worker.

**Where workers run.** Any machine with Go or a release binary: the team's laptops on one network count as separate machines for the report. The report states which machines were used. A local run of one coordinator and two worker processes, one killed halfway, ran 3,000 seeds with 6 ranges reassigned, 0 duplicates, 0 mismatches, and the same 390 failing seeds and the same `.pappus` bytes as `diaspore dandelion`. Lease handling took about 2 µs of coordinator time and about 230 µs of worker wait over loopback.

## Consequences

Scaling out needs no new runtime: the same binary is the coordinator and the worker, and each worker reuses `dandelion.Seed`, so every machine runs a seed the same way one machine does. A dead worker costs at most one lease length of waiting plus re-running its unfinished range. Requiring the same config file on every machine is one more thing to copy, but it is what makes the matching check safe. The coordinator holds every finished seed's hash in memory, about 100 bytes a seed, so a million-seed sweep needs about 100 MB, and the report's sweeps are a few thousand seeds. The bottleneck across machines is not measured yet: E3 needs at least two real machines and four workers.
