package network

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/ru-dr/diaspore/internal/protocol"
	"github.com/ru-dr/diaspore/internal/seed"
	"github.com/ru-dr/diaspore/internal/sim"
	"github.com/ru-dr/diaspore/internal/trace"
	"github.com/ru-dr/diaspore/internal/vtime"
)

func newNet(t *testing.T, master uint64, base Span, rules ...Rule) *Network {
	t.Helper()
	n, err := New(seed.NewSource(master), base, rules)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

var ping = protocol.Send{To: "n2", Body: json.RawMessage(`{"op":"ping"}`)}

// arrivals routes count sends from n1 at time now and returns every arrival time, in order.
func arrivals(n *Network, now vtime.Time, count int) []vtime.Time {
	var out []vtime.Time
	for i := 0; i < count; i++ {
		evs, _ := n.Route(now, "n1", ping)
		for _, e := range evs {
			out = append(out, e.Time)
		}
	}
	return out
}

// TestArrivalInsideRange is the build guide's first CP6 check.
func TestArrivalInsideRange(t *testing.T) {
	n := newNet(t, 7, Span{1_000, 50_000})
	seen := map[vtime.Time]bool{}
	for _, at := range arrivals(n, 500, 1000) {
		if at < 500+1_000 || at > 500+50_000 {
			t.Fatalf("arrival %d outside now+[1000, 50000]", at)
		}
		seen[at] = true
	}
	if len(seen) < 100 {
		t.Fatalf("only %d distinct arrival times in 1000 sends; the delay is not being drawn", len(seen))
	}
}

// TestSameSeedSameArrivals is the build guide's second CP6 check.
func TestSameSeedSameArrivals(t *testing.T) {
	a := arrivals(newNet(t, 42, Span{0, 10_000}), 0, 200)
	b := arrivals(newNet(t, 42, Span{0, 10_000}), 0, 200)
	if !reflect.DeepEqual(a, b) {
		t.Fatal("same seed gave different arrival times")
	}
	if c := arrivals(newNet(t, 43, Span{0, 10_000}), 0, 200); reflect.DeepEqual(a, c) {
		t.Fatal("a different seed gave the same arrival times")
	}
}

// TestWideRangeReorders is the build guide's third CP6 check: a message sent later can arrive first,
// so the network needs no separate reorder fault.
func TestWideRangeReorders(t *testing.T) {
	n := newNet(t, 1, Span{0, 100_000})
	overtaken := 0
	for i := 0; i < 100; i++ {
		first, _ := n.Route(vtime.Time(i*10), "n1", ping)
		second, _ := n.Route(vtime.Time(i*10+1), "n1", ping)
		if second[0].Time < first[0].Time {
			overtaken++
		}
	}
	if overtaken == 0 {
		t.Fatal("no message ever overtook an earlier one")
	}
}

// TestPingPongOverNetwork is CP6's done-when check: ping-pong runs over the simulated network.
func TestPingPongOverNetwork(t *testing.T) {
	run := func() (sim.Result, []vtime.Time) {
		n := newNet(t, 99, Span{1_000, 5_000})
		s := sim.New(1_000_000)
		if err := s.Schedule(sim.NewMessage(0, "n1", "n2", `{"op":"ping"}`)); err != nil {
			t.Fatal(err)
		}
		var times []vtime.Time
		res, err := s.Run(func(s *sim.Sim, ev sim.Event) error {
			times = append(times, s.Now())
			if len(times) > 10 {
				return nil
			}
			evs, _ := n.Route(s.Now(), ev.Node, protocol.Send{To: ev.Message.From, Body: json.RawMessage(ev.Message.Body)})
			for _, e := range evs {
				if err := s.Schedule(e); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return res, times
	}
	res, times := run()
	if res.Steps != 11 || res.Reason != sim.StopQueueEmpty {
		t.Fatalf("want 11 hops ending with an empty queue, got %+v", res)
	}
	for i := 1; i < len(times); i++ {
		if gap := times[i] - times[i-1]; gap < 1_000 || gap > 5_000 {
			t.Fatalf("hop %d took %d, outside the 1000-5000 delay", i, gap)
		}
	}
	if _, again := run(); !reflect.DeepEqual(times, again) {
		t.Fatal("ping-pong over the network is not deterministic")
	}
}

// TestDropChanceOneAndZero is the build guide's first CP14 check.
func TestDropChanceOneAndZero(t *testing.T) {
	all := newNet(t, 3, Span{}, Rule{Fault: trace.KindDrop, Chance: 1})
	if got := arrivals(all, 0, 100); len(got) != 0 {
		t.Fatalf("chance 1 let %d messages through", len(got))
	}
	none := newNet(t, 3, Span{}, Rule{Fault: trace.KindDrop, Chance: 0})
	if got := arrivals(none, 0, 100); len(got) != 100 {
		t.Fatalf("chance 0 dropped %d messages", 100-len(got))
	}
	some := newNet(t, 3, Span{}, Rule{Fault: trace.KindDrop, Chance: 0.5})
	if got := len(arrivals(some, 0, 1000)); got < 400 || got > 600 {
		t.Fatalf("chance 0.5 let %d of 1000 through", got)
	}
}

// TestDuplicateDeliversTwice is the build guide's second CP14 check.
func TestDuplicateDeliversTwice(t *testing.T) {
	n := newNet(t, 5, Span{100, 900}, Rule{Fault: trace.KindDuplicate, Chance: 1})
	evs, lines := n.Route(10, "n1", ping)
	if len(evs) != 2 {
		t.Fatalf("want 2 copies, got %d", len(evs))
	}
	for _, e := range evs {
		if e.Node != "n2" || e.Message.From != "n1" || e.Message.Body != `{"op":"ping"}` || e.Time < 110 || e.Time > 910 {
			t.Fatalf("bad copy %+v", e)
		}
	}
	if len(lines) != 1 || lines[0].Kind != trace.KindDuplicate || *lines[0].Arrive != evs[1].Time {
		t.Fatalf("want one duplicate line giving the extra copy's arrival, got %+v", lines)
	}
}

// TestRulesTouchOnlyMatches is the build guide's third CP14 check.
func TestRulesTouchOnlyMatches(t *testing.T) {
	n := newNet(t, 8, Span{},
		Rule{Fault: trace.KindDrop, Chance: 1, From: []string{"n1"}, To: []string{"n2"}},
		Rule{Fault: trace.KindDelay, Chance: 1, To: []string{"n3"}, Amount: Span{500, 500}},
	)
	if evs, _ := n.Route(0, "n1", ping); len(evs) != 0 {
		t.Fatal("n1 to n2 should be dropped")
	}
	if evs, lines := n.Route(0, "n3", ping); len(evs) != 1 || evs[0].Time != 0 || len(lines) != 0 {
		t.Fatalf("n3 to n2 matches no rule and should arrive untouched, got %+v %+v", evs, lines)
	}
	evs, lines := n.Route(0, "n2", protocol.Send{To: "n3", Body: json.RawMessage(`{}`)})
	if len(evs) != 1 || evs[0].Time != 500 || len(lines) != 1 || *lines[0].Rule != 1 {
		t.Fatalf("n2 to n3 should only be delayed by rule 1, got %+v %+v", evs, lines)
	}
}

// TestSameSeedSameDrops is the build guide's fourth CP14 check.
func TestSameSeedSameDrops(t *testing.T) {
	pattern := func(master uint64) []bool {
		n := newNet(t, master, Span{}, Rule{Fault: trace.KindDrop, Chance: 0.3})
		var out []bool
		for i := 0; i < 200; i++ {
			evs, _ := n.Route(0, "n1", ping)
			out = append(out, len(evs) == 0)
		}
		return out
	}
	if !reflect.DeepEqual(pattern(11), pattern(11)) {
		t.Fatal("same seed gave different drops")
	}
	if reflect.DeepEqual(pattern(11), pattern(12)) {
		t.Fatal("different seeds gave the same 200 drops")
	}
}

// TestFaultsInTrace is CP14's done-when check: every fault yields a trace line naming its rule.
func TestFaultsInTrace(t *testing.T) {
	n := newNet(t, 2, Span{10, 10},
		Rule{Fault: trace.KindDelay, Chance: 1, Amount: Span{40, 40}},
		Rule{Fault: trace.KindDuplicate, Chance: 1},
		Rule{Fault: trace.KindDrop, Chance: 1, From: []string{"n9"}},
	)
	evs, lines := n.Route(100, "n1", ping)
	if len(evs) != 2 || evs[0].Time != 150 || evs[1].Time != 110 {
		t.Fatalf("want the delayed original at 150 and the copy at 110, got %+v", evs)
	}
	want := []struct {
		kind   string
		rule   int
		arrive vtime.Time
	}{{trace.KindDelay, 0, 150}, {trace.KindDuplicate, 1, 110}}
	if len(lines) != len(want) {
		t.Fatalf("want %d lines, got %+v", len(want), lines)
	}
	for i, w := range want {
		l := lines[i]
		if l.Kind != w.kind || *l.Rule != w.rule || *l.Arrive != w.arrive || l.Node != "n2" || l.From != "n1" || l.Time != 100 || string(l.Body) != `{"op":"ping"}` {
			t.Fatalf("line %d = %+v, want %+v", i, l, w)
		}
	}
	if evs, lines := n.Route(0, "n9", ping); len(evs) != 0 || lines[len(lines)-1].Kind != trace.KindDrop {
		t.Fatalf("both copies from n9 should be dropped by rule 2: %+v %+v", evs, lines)
	}
}

// TestAddingRuleKeepsEarlierDraws: each rule has its own stream, so a rule added at the end does not
// change what the earlier rules do.
func TestAddingRuleKeepsEarlierDraws(t *testing.T) {
	drop := Rule{Fault: trace.KindDrop, Chance: 0.5}
	a := newNet(t, 6, Span{0, 1000}, drop)
	b := newNet(t, 6, Span{0, 1000}, drop, Rule{Fault: trace.KindDrop, Chance: 0, To: []string{"zz"}})
	if !reflect.DeepEqual(arrivals(a, 0, 300), arrivals(b, 0, 300)) {
		t.Fatal("a rule that never matches changed the run")
	}
}

// TestCutSendIsLost: a send the Cutter cuts never arrives, writes one cut line naming the rule, and runs no other rule.
func TestCutSendIsLost(t *testing.T) {
	n := newNet(t, 4, Span{10, 10}, Rule{Fault: trace.KindDuplicate, Chance: 1})
	n.SetCut(func(now vtime.Time, from, to string) (int, bool) { return 2, now < 100 && from == "n1" })
	evs, lines := n.Route(50, "n1", ping)
	if len(evs) != 0 || len(lines) != 1 || lines[0].Kind != trace.KindCut || *lines[0].Rule != 2 || lines[0].Node != "n2" || lines[0].From != "n1" {
		t.Fatalf("want one cut line for rule 2 and no arrivals, got %+v %+v", evs, lines)
	}
	if evs, _ := n.Route(100, "n1", ping); len(evs) != 2 {
		t.Fatalf("after the cut ends the send should flow and be duplicated, got %+v", evs)
	}
}

// TestPlaceholderKeepsConfigIndex: a Rule with no Fault holds a crash or partition rule's place, so the
// message rule after it keeps its config index in the trace.
func TestPlaceholderKeepsConfigIndex(t *testing.T) {
	n := newNet(t, 1, Span{}, Rule{}, Rule{Fault: trace.KindDrop, Chance: 1})
	if _, lines := n.Route(0, "n1", ping); len(lines) != 1 || *lines[0].Rule != 1 {
		t.Fatalf("the drop is faults[1], got %+v", lines)
	}
}

func TestNewRejectsBadRules(t *testing.T) {
	src := seed.NewSource(1)
	for _, c := range []struct {
		base  Span
		rules []Rule
	}{
		{Span{5, 1}, nil},
		{Span{-1, 1}, nil},
		{Span{}, []Rule{{Fault: "crash", Chance: 1}}},
		{Span{}, []Rule{{Fault: trace.KindDrop, Chance: 1.5}}},
		{Span{}, []Rule{{Fault: trace.KindDelay, Chance: 1, Amount: Span{9, 3}}}},
	} {
		if _, err := New(src, c.base, c.rules); err == nil {
			t.Errorf("New(%v, %+v) should fail", c.base, c.rules)
		}
	}
}
