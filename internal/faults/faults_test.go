package faults

import (
	"reflect"
	"sort"
	"testing"

	"github.com/ru-dr/diaspore/internal/seed"
	"github.com/ru-dr/diaspore/internal/vtime"
)

var three = []string{"n1", "n2", "n3"}

const ms = vtime.Time(1_000)

func plan(t *testing.T, master uint64, nodes []string, until vtime.Time, crashes []CrashRule, parts []PartitionRule) Schedule {
	t.Helper()
	s, err := Plan(seed.NewSource(master), nodes, until, crashes, parts)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

var (
	someCrashes = []CrashRule{{Rule: 0, Every: Span{5 * ms, 20 * ms}, RestartAfter: Span{1 * ms, 3 * ms}}}
	someSplits  = []PartitionRule{{Rule: 1, Every: Span{10 * ms, 30 * ms}, HealAfter: Span{2 * ms, 5 * ms}}}
)

// TestSameSeedSameSchedule is the build guide's third CP15 check.
func TestSameSeedSameSchedule(t *testing.T) {
	a := plan(t, 42, three, 1000*ms, someCrashes, someSplits)
	b := plan(t, 42, three, 1000*ms, someCrashes, someSplits)
	if !reflect.DeepEqual(a, b) {
		t.Fatal("the same seed planned a different schedule")
	}
	if len(a.Crashes) < 10 || len(a.Splits) < 10 {
		t.Fatalf("1s of 5-20ms gaps should plan many crashes and splits, got %d and %d", len(a.Crashes), len(a.Splits))
	}
	if c := plan(t, 43, three, 1000*ms, someCrashes, someSplits); reflect.DeepEqual(a, c) {
		t.Fatal("a different seed planned the same schedule")
	}
}

// TestCutDuringPartitionOnly is the build guide's first two CP15 checks: no message crosses between groups
// while a partition is on, and messages flow again once it heals.
func TestCutDuringPartitionOnly(t *testing.T) {
	rule := PartitionRule{Rule: 3, Every: Span{10 * ms, 20 * ms}, HealAfter: Span{2 * ms, 5 * ms}, Groups: [][]string{{"n1"}, {"n2", "n3"}}}
	s := plan(t, 7, three, 200*ms, nil, []PartitionRule{rule})
	if len(s.Splits) == 0 {
		t.Fatal("no partitions planned")
	}
	if _, cut := s.Cut(s.Splits[0].At-1, "n1", "n2"); cut {
		t.Fatal("cut before the first partition")
	}
	for _, sp := range s.Splits {
		for _, now := range []vtime.Time{sp.At, (sp.At + sp.Heal) / 2, sp.Heal - 1} {
			if r, cut := s.Cut(now, "n1", "n2"); !cut || r != 3 {
				t.Fatalf("n1 to n2 at %d crossed the partition %+v", now, sp)
			}
			if _, cut := s.Cut(now, "n3", "n1"); !cut {
				t.Fatalf("n3 to n1 at %d crossed the partition %+v", now, sp)
			}
			if _, cut := s.Cut(now, "n2", "n3"); cut {
				t.Fatalf("n2 to n3 are in one group, but were cut at %d", now)
			}
			if _, cut := s.Cut(now, "n1", "c1"); cut {
				t.Fatal("a name in no group must never be cut")
			}
		}
		if _, cut := s.Cut(sp.Heal, "n1", "n2"); cut {
			t.Fatalf("still cut at heal time %d", sp.Heal)
		}
	}
}

// TestTimesInsideRanges: each quiet gap starts at the previous restart or heal, and every length is in its range.
func TestTimesInsideRanges(t *testing.T) {
	s := plan(t, 5, three, 2000*ms, someCrashes, someSplits)
	end := vtime.Time(0)
	for _, c := range s.Crashes {
		if gap := c.At - end; gap < 5*ms || gap > 20*ms {
			t.Fatalf("crash gap %d outside 5-20ms", gap)
		}
		if down := c.Restart - c.At; down < 1*ms || down > 3*ms {
			t.Fatalf("down for %d, outside 1-3ms", down)
		}
		end = c.Restart
	}
	end = 0
	for _, sp := range s.Splits {
		if gap := sp.At - end; gap < 10*ms || gap > 30*ms {
			t.Fatalf("partition gap %d outside 10-30ms", gap)
		}
		end = sp.Heal
	}
}

// TestRandomSplitIsTwoGroups: with no groups given, every partition splits all nodes into two non-empty groups.
func TestRandomSplitIsTwoGroups(t *testing.T) {
	five := []string{"n1", "n2", "n3", "n4", "n5"}
	s := plan(t, 9, five, 1000*ms, nil, someSplits)
	shapes := map[string]bool{}
	for _, sp := range s.Splits {
		if len(sp.Groups) != 2 || len(sp.Groups[0]) == 0 || len(sp.Groups[1]) == 0 {
			t.Fatalf("want two non-empty groups, got %v", sp.Groups)
		}
		all := append(append([]string(nil), sp.Groups[0]...), sp.Groups[1]...)
		sort.Strings(all)
		if !reflect.DeepEqual(all, five) {
			t.Fatalf("groups %v do not hold every node once", sp.Groups)
		}
		shapes[sp.Groups[0][0]+"|"+sp.Groups[1][0]] = true
	}
	if len(shapes) < 2 {
		t.Fatal("every random split came out the same")
	}
}

// TestCrashOnDownNodeSkipped: a crash aimed at a node that is still down is dropped, so restarts never stack.
func TestCrashOnDownNodeSkipped(t *testing.T) {
	long := CrashRule{Rule: 0, Every: Span{1 * ms, 1 * ms}, RestartAfter: Span{50 * ms, 50 * ms}, Nodes: []string{"n1"}}
	short := CrashRule{Rule: 1, Every: Span{2 * ms, 2 * ms}, RestartAfter: Span{1 * ms, 1 * ms}, Nodes: []string{"n1"}}
	s := plan(t, 1, three, 200*ms, []CrashRule{long, short}, nil)
	upAt := vtime.Time(0)
	for _, c := range s.Crashes {
		if c.At < upAt {
			t.Fatalf("crash at %d while n1 is down until %d", c.At, upAt)
		}
		upAt = c.Restart
	}
	if s.Crashes[0].Rule != 0 || s.Crashes[0].At != 1*ms {
		t.Fatalf("the first crash should be rule 0 at 1ms, got %+v", s.Crashes[0])
	}
}

// TestCrashPicksFromNodes: a rule with nodes only ever crashes those.
func TestCrashPicksFromNodes(t *testing.T) {
	r := someCrashes[0]
	r.Nodes = []string{"n2"}
	for _, c := range plan(t, 3, three, 500*ms, []CrashRule{r}, nil).Crashes {
		if c.Node != "n2" {
			t.Fatalf("crashed %s, the rule only names n2", c.Node)
		}
	}
}

// TestAddingRuleKeepsEarlierPlan: each rule has its own stream, so a new rule leaves the others' times alone.
func TestAddingRuleKeepsEarlierPlan(t *testing.T) {
	r := someCrashes[0]
	r.Nodes = []string{"n1"}
	other := CrashRule{Rule: 5, Every: Span{1 * ms, 9 * ms}, RestartAfter: Span{1 * ms, 1 * ms}, Nodes: []string{"n3"}}
	a := plan(t, 8, three, 500*ms, []CrashRule{r}, nil)
	b := plan(t, 8, three, 500*ms, []CrashRule{r, other}, someSplits)
	var fromR []Crash
	for _, c := range b.Crashes {
		if c.Rule == 0 {
			fromR = append(fromR, c)
		}
	}
	if !reflect.DeepEqual(a.Crashes, fromR) {
		t.Fatal("adding rules changed rule 0's crashes")
	}
}

func TestPlanRejects(t *testing.T) {
	src := seed.NewSource(1)
	if _, err := Plan(src, three, ms, []CrashRule{{Every: Span{0, 5}, RestartAfter: Span{1, 1}}}, nil); err == nil {
		t.Error("an every that can be 0 would plan forever")
	}
	if _, err := Plan(src, three, ms, nil, []PartitionRule{{Every: Span{5, 1}, HealAfter: Span{1, 1}}}); err == nil {
		t.Error("a backwards range should fail")
	}
	if _, err := Plan(src, []string{"n1"}, ms, nil, []PartitionRule{{Every: Span{1, 1}, HealAfter: Span{1, 1}}}); err == nil {
		t.Error("a random split of one node should fail")
	}
}
