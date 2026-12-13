// Package check holds the checkers: rules a run's history must keep (design.md section 9).
package check

import (
	"fmt"

	"github.com/ru-dr/diaspore/internal/vtime"
	"github.com/ru-dr/diaspore/internal/workload"
)

// AckedViolation is one get that broke the acked-writes rule.
type AckedViolation struct {
	Get   workload.Entry // the get that read the wrong thing
	Acked workload.Entry // the acked put it should have seen, or something newer
}

// At is when the get that broke the rule ended.
func (v AckedViolation) At() vtime.Time { return v.Get.End }

func (v AckedViolation) String() string {
	read := "nothing"
	if v.Get.Value != nil {
		read = fmt.Sprintf("%q", *v.Get.Value)
	}
	return fmt.Sprintf("get by %s (req %d) of %q at %d returned %s, but put %q by %s was acked at %d",
		v.Get.Client, v.Get.Req, v.Get.Key, v.Get.Start, read, deref(v.Acked.Value), v.Acked.Client, v.Acked.End)
}

// AckedWrites checks the rule in ADR 0024: once a put is acknowledged, every get on that key that starts
// after the acknowledgement returns that put's value, or the value of a put that could have happened after it.
//
// A put P could have happened after an acked put W, and before a get G, when P did not fail, P is not
// before W, and G is not before P. See before for what before means. Gets that did not end ok read nothing
// and are skipped.
// It returns every violation, in history order; none means the history passes.
func AckedWrites(history []workload.Entry) []AckedViolation {
	puts := map[string][]workload.Entry{} // by key
	for _, e := range history {
		if e.Op == workload.OpPut {
			puts[e.Key] = append(puts[e.Key], e)
		}
	}
	var out []AckedViolation
	for _, g := range history {
		if g.Op != workload.OpGet || g.Outcome != workload.OK {
			continue
		}
		ps := puts[g.Key]
		saw := writer(ps, g)
		var missed *workload.Entry
		for i, w := range ps {
			if !before(w, g) {
				continue // not acked before the get started, so the get need not see it
			}
			if saw >= 0 && (saw == i || !before(ps[saw], w)) {
				continue // the get saw w, or a put that could have come after w
			}
			if missed == nil || w.End > missed.End {
				missed = &ps[i] // report the latest acked put the get missed
			}
		}
		if missed != nil {
			out = append(out, AckedViolation{Get: g, Acked: *missed})
		}
	}
	return out
}

// writer is the index of the put whose value get g returned, or -1 when g returned nothing or a value no
// usable put wrote: one that failed, or one that started only after g ended. The workload gives every put a
// different value (ADR 0022).
func writer(puts []workload.Entry, g workload.Entry) int {
	if g.Value == nil {
		return -1
	}
	for i, p := range puts {
		if p.Value != nil && *p.Value == *g.Value {
			if p.Outcome == workload.Fail || before(g, p) {
				return -1
			}
			return i
		}
	}
	return -1
}

// before reports whether a finished before b started, so a took effect first.
//   - Only an ok request is ever before another. A failed one never happened, and an unknown one may take
//     effect at any time after it starts (ADR 0021).
//   - One client's requests are in order: it sends the next only after the last one finished (ADR 0022),
//     often at the same virtual time.
//   - Requests from different clients at the same virtual time overlap, since the history does not say
//     which came first.
func before(a, b workload.Entry) bool {
	if a.Outcome != workload.OK {
		return false
	}
	if a.Client == b.Client {
		return a.Req < b.Req
	}
	return a.End < b.Start
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
