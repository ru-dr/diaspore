# 0018. Simulated network and message faults

## Status

Accepted, 2026-12-11 (proposed 2026-12-10). Merged in #37.

## Context

CP6 makes every message between florets travel through Diaspore with a seeded delay, and CP14 lets rules in `diaspore.yaml` delay, drop, or duplicate messages. The build guide asks what the network holds, where the delay comes from, whether reordering needs its own fault, what a rule looks like, what happens when two rules match one message, and which random stream faults draw from. Every fault must show up in the trace with the rule that caused it.

## Decision

The network, in internal/network, holds one base delay range and the list of message fault rules, and draws every choice from the run's seed. It is the lockstep driver's `Router`: for each send in a reply, it returns the message events to schedule and a trace line for every fault that fired.

**Base delay.** Every message draws a delay from `network.delay` in `diaspore.yaml`, both ends included, such as `1ms-20ms`. Left out, it is `0s`, an ideal network where a message arrives at the time it was sent. Draws come from the seed stream `network/delay`.

**No reorder fault.** Each message draws its own delay, and the network keeps no per-link order, so with a wide range a later message can arrive first, as over UDP. Reordering comes from delay alone.

**A rule** is: which messages, what goes wrong, and how often. `from` and `to` list node names, one name or a list, and a missing one matches any node. `fault` is `delay` (add a delay drawn from `amount`), `drop` (lose the message), or `duplicate` (send an extra copy). `chance` is the probability from 0 to 1 that the rule fires on a message it matches. A delay rule with no `chance` always fires.

**Several rules** all apply, in the order they are written. A send starts as one copy with its base delay. Each matching rule then runs on every copy it gets: drop removes the copy, delay adds to its delay, and duplicate adds a new copy with its own base delay, which only the rules after it see. A drop after a duplicate can therefore lose one copy and keep the other.

**Randomness.** Rule `i` draws from its own stream, `network/rule/<i>`, and a matching rule draws once per copy whether or not it fires, so its stream stays in step. Adding a rule at the end never changes what the earlier rules do. A chance is checked as `Float64() < chance`, which is exact on every OS, so `chance: 1` always fires and `chance: 0` never does.

**Trace.** Every fault that fires writes a line, in the step whose reply made the send: `delay`, `drop`, or `duplicate`, with the step, time, target `node`, `from`, `rule` (its index in `faults`), the message `body`, and for delay and duplicate the `arrive` time of the affected copy. A message that reaches a node that is down (ADR 0010) writes a `lost` line in the step where it arrives. A plain base delay is not a fault and writes no line: the message step at arrival shows it. Step and crash lines are unchanged (ADR 0014).

## Consequences

Every delivery choice comes from the seed and is visible in the trace, and rules can be added at the end of a config without changing what earlier ones did. Message faults live in internal/network rather than internal/faults, since they only change what the network delivers; crash schedules and partitions (CP15) can still go in internal/faults. Rules are numbered by their position in `faults`, so while crash rules are refused by `diaspore run`, a trace's rule index is the config index. CP15 must keep the two in step when crash rules arrive. `from` and `to` accept node names only; CP16 may extend them to clients.
