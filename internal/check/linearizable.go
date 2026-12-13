package check

import (
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/anishathalye/porcupine"

	"github.com/ru-dr/diaspore/internal/vtime"
	"github.com/ru-dr/diaspore/internal/workload"
)

// LinearTimeout is how long Porcupine may search one key's history. Checking linearizability is NP-complete, but
// one key of a 200-request run is a few dozen requests and takes milliseconds.
const LinearTimeout = 30 * time.Second

// LinearViolation is one key whose requests fit no single order (ADR 0032).
type LinearViolation struct {
	Key   string
	Ops   int            // requests on the key that the check used
	Stuck workload.Entry // the first request, by end time, outside the longest order Porcupine found
	// Undecided means Porcupine ran out of time. The key may be fine; the run is flagged so it is looked at.
	Undecided bool
}

func (v LinearViolation) At() vtime.Time { return v.Stuck.End }

func (v LinearViolation) String() string {
	if v.Undecided {
		return fmt.Sprintf("key %q: could not decide within %s whether its %d requests are linearizable", v.Key, LinearTimeout, v.Ops)
	}
	return fmt.Sprintf("key %q: no single order of its %d requests fits one copy of the data; the longest stops before %s",
		v.Key, v.Ops, describe(v.Stuck))
}

func describe(e workload.Entry) string {
	switch {
	case e.Op == workload.OpPut:
		return fmt.Sprintf("put %q by %s (req %d) at %d-%d", deref(e.Value), e.Client, e.Req, e.Start, e.End)
	case e.Value == nil:
		return fmt.Sprintf("get by %s (req %d) at %d-%d, which returned nothing", e.Client, e.Req, e.Start, e.End)
	default:
		return fmt.Sprintf("get by %s (req %d) at %d-%d, which returned %q", e.Client, e.Req, e.Start, e.End, *e.Value)
	}
}

// register is the state of one key: its value, or none. It is comparable, so Porcupine's default equality works.
type register struct {
	set   bool
	value string
}

type linInput struct {
	put   bool
	value string // for a put
}

// linModel is one key of the store as one copy of the data: a put sets the value, and a get returns it.
var linModel = porcupine.Model{
	Init: func() interface{} { return register{} },
	Step: func(state, input, output interface{}) (bool, interface{}) {
		in := input.(linInput)
		if in.put {
			return true, register{set: true, value: in.value}
		}
		return output.(register) == state.(register), state
	},
}

// Linearizable checks that every key's requests could have happened one at a time, each at an instant between its
// start and its end, against a single copy of the data (design.md section 9, ADR 0032). Keys are independent, so
// each is checked on its own, in sorted order, which keeps the result the same on every run.
//
// How the history maps onto Porcupine (ADR 0021):
//   - An ok put happened between its start and end. An unknown put may take effect at any time after it starts,
//     so its end is infinite. A failed put never happened and is left out.
//   - An ok get read its value at an instant between its start and end. A get that did not end ok read nothing
//     and is left out.
//   - Requests at the same virtual time overlap, since the history does not say which came first, with one
//     exception: a client sends its next request when its last one finishes, often at the same virtual time
//     (ADR 0022). When those two are the only events on the key at that time, the next request comes after.
func Linearizable(history []workload.Entry) []LinearViolation {
	byKey := map[string][]workload.Entry{}
	for _, e := range history {
		switch {
		case e.Op == workload.OpPut && e.Outcome != workload.Fail:
		case e.Op == workload.OpGet && e.Outcome == workload.OK:
		default:
			continue
		}
		byKey[e.Key] = append(byKey[e.Key], e)
	}
	keys := make([]string, 0, len(byKey))
	for k := range byKey {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var out []LinearViolation
	for _, k := range keys {
		entries := byKey[k]
		after := ordered(entries)
		ops := make([]porcupine.Operation, len(entries))
		for i, e := range entries {
			// Times are doubled so a request that must follow its client's last one can start half a step later.
			op := porcupine.Operation{Call: 2 * int64(e.Start), Return: 2 * int64(e.End)}
			if after[i] {
				op.Call++
			}
			if e.Op == workload.OpPut {
				op.Input = linInput{put: true, value: deref(e.Value)}
				op.Output = register{}
				if e.Outcome == workload.Unknown {
					op.Return = math.MaxInt64
				}
			} else {
				op.Input = linInput{}
				if e.Value != nil {
					op.Output = register{set: true, value: *e.Value}
				} else {
					op.Output = register{}
				}
			}
			ops[i] = op
		}
		res, info := porcupine.CheckOperationsVerbose(linModel, ops, LinearTimeout)
		switch res {
		case porcupine.Ok:
			continue
		case porcupine.Unknown:
			out = append(out, LinearViolation{Key: k, Ops: len(ops), Stuck: lastEnd(entries), Undecided: true})
		default:
			out = append(out, LinearViolation{Key: k, Ops: len(ops), Stuck: stuck(entries, info)})
		}
	}
	return out
}

// ordered marks the requests that start exactly when their client's previous request on the key ended ok, where
// those two are the only events on the key at that time. Each marked request must come after the previous one.
// With any other event at that time, the tie stays an overlap, so no request of another client is ever put in
// an order the history does not show.
func ordered(entries []workload.Entry) []bool {
	events := map[vtime.Time]int{}
	for _, e := range entries {
		events[e.Start]++
		if !(e.Op == workload.OpPut && e.Outcome == workload.Unknown) {
			events[e.End]++
		}
	}
	byClient := map[string][]int{}
	for i, e := range entries {
		byClient[e.Client] = append(byClient[e.Client], i)
	}
	out := make([]bool, len(entries))
	for _, idx := range byClient {
		sort.Slice(idx, func(a, b int) bool { return entries[idx[a]].Req < entries[idx[b]].Req })
		for j := 1; j < len(idx); j++ {
			prev, next := entries[idx[j-1]], entries[idx[j]]
			if prev.Outcome == workload.OK && prev.End == next.Start && events[next.Start] == 2 {
				out[idx[j]] = true
			}
		}
	}
	return out
}

// stuck finds the request where the longest order Porcupine built stops: of the requests outside it, the one
// that ended first. With several longest orders, the first one found is used.
func stuck(entries []workload.Entry, info porcupine.LinearizationInfo) workload.Entry {
	var longest []int
	for _, part := range info.PartialLinearizations() {
		for _, lin := range part {
			if len(lin) > len(longest) {
				longest = lin
			}
		}
	}
	in := make(map[int]bool, len(longest))
	for _, id := range longest {
		in[id] = true
	}
	best := -1
	for i, e := range entries {
		if in[i] {
			continue
		}
		if best < 0 || e.End < entries[best].End || (e.End == entries[best].End && i < best) {
			best = i
		}
	}
	if best < 0 {
		return lastEnd(entries)
	}
	return entries[best]
}

func lastEnd(entries []workload.Entry) workload.Entry {
	last := entries[0]
	for _, e := range entries[1:] {
		if e.End > last.End {
			last = e
		}
	}
	return last
}
