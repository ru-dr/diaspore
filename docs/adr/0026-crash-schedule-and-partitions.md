# 0026. Crash schedule and partitions

## Status

Accepted, 2026-12-12

## Context

CP15 crashes florets on a seeded schedule and splits the network into groups. The build guide asks three things first: a partition's shape in one sentence, whether messages that cross a partition are dropped or held until it heals, and how crash and partition times are picked from the seed. The config already parsed `fault: crash` with `every` and `restart_after`, `run.Seed` refused it, and ADR 0018 left CP15 to keep trace rule numbers equal to config positions once crash rules exist.

## Decision

**A partition**, in one sentence: from a seeded start time, the listed groups of nodes cannot reach each other, and `heal_after` later the split is gone.

```yaml
- fault: partition
  every: 10s-30s            # quiet gap before each partition
  heal_after: 2s-5s         # how long each one lasts
  groups: [[n1], [n2, n3]]  # optional
```

`groups` needs at least two groups, and a node can be in only one. A node in no group can still reach everyone, which allows partial partitions. With no `groups`, every partition is a fresh seeded split of all nodes into two non-empty groups.

**Crossing messages are dropped**, not held. A cut cable loses packets, and holding them would hide the bugs a partition is meant to find. The network decides when a message is sent, the same place it decides delays and drops: a send between two groups of an active partition writes a `cut` line with the rule, and draws nothing from the seed. A message already in flight when a partition starts still arrives.

**A crash rule** keeps `every` and `restart_after`, and adds an optional `nodes`: the nodes it may pick, any node when left out. Each crash picks one node from the seed.

**Times from the seed.** `every` is the quiet gap from the end of one crash or partition (its restart or heal) to the start of the next, so a rule never overlaps itself. Rule `i` draws from its own stream, `faults/rule/<i>`, in a fixed order: the gap, then the node or the groups, then the length. The whole schedule is planned in internal/faults before the run starts, until `run.duration`, and every crash, restart, partition, and heal goes into the queue at time 0. So a planned event at time t runs before any floret event at t, and adding a rule never changes when the others fire. `every` must start above 0, and so must `heal_after`.

**Overlaps.** A crash aimed at a node that is still down from another rule is skipped, along with its restart, so restarts never stack. Two partitions can be on at once; a message is cut if any of them separates its two ends.

**Trace.** Crash lines are unchanged. New lines: `partition` and `heal`, each with the rule and the `groups`, and no node; `cut`, shaped like a drop line. Every rule number in the trace is the rule's position in `faults`: run.Seed hands the network an empty placeholder for each crash or partition rule, so the message rules after it keep their index. Traces of configs without crash or partition rules do not change.

## Consequences

The same seed gives the same schedule, which a test checks by comparing two planned schedules directly, and the schedule can be read in the trace. Planning up front means the schedule cannot react to what florets do, such as crashing whichever node is the leader; a later fault kind could add that. Partitions only cut node-to-node messages, so clients (CP16) always reach every node. `sim.Event` holds partition data behind a pointer, so events stay comparable.
