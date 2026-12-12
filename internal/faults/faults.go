// Package faults plans a run's crashes and partitions from its seed, all at once before the run starts (CP15, ADR 0026).
package faults

import (
	"fmt"
	"math/rand/v2"
	"sort"

	"github.com/ru-dr/diaspore/internal/seed"
	"github.com/ru-dr/diaspore/internal/vtime"
)

// Span is a range of virtual time to draw from, both ends included.
type Span struct {
	Min, Max vtime.Time
}

// CrashRule crashes one node, picked from Nodes (any node when empty), after each quiet gap drawn from Every,
// and restarts it RestartAfter later. The gap starts at the previous restart, so one rule never overlaps itself.
type CrashRule struct {
	Rule         int // position in the config's faults list, used in stream names and trace lines
	Every        Span
	RestartAfter Span
	Nodes        []string
}

// PartitionRule splits the nodes into Groups after each quiet gap drawn from Every, and heals HealAfter later.
// With no Groups, every partition is a fresh seeded split into two. Nodes in no group can reach everyone.
type PartitionRule struct {
	Rule      int
	Every     Span
	HealAfter Span
	Groups    [][]string
}

// Crash is one planned crash: Node goes down at At and restarts at Restart.
type Crash struct {
	Rule        int
	Node        string
	At, Restart vtime.Time
}

// Split is one planned partition, cut from At until just before Heal.
type Split struct {
	Rule     int
	At, Heal vtime.Time
	Groups   [][]string
}

// Schedule is every crash and partition of a run, each list sorted by start time, then rule.
type Schedule struct {
	Crashes []Crash
	Splits  []Split
}

// Plan draws every crash and partition that starts by until. Rule i draws from its own stream, faults/rule/<i>,
// so adding a rule never changes what the others do. A crash aimed at a node that is still down is skipped,
// along with its restart.
func Plan(seeds *seed.Source, nodes []string, until vtime.Time, crashes []CrashRule, parts []PartitionRule) (Schedule, error) {
	var s Schedule
	for _, r := range crashes {
		if err := checkGap(r.Rule, r.Every, r.RestartAfter); err != nil {
			return Schedule{}, err
		}
		pool := r.Nodes
		if len(pool) == 0 {
			pool = nodes
		}
		rng := stream(seeds, r.Rule)
		for end := vtime.Time(0); ; {
			at := end + draw(rng, r.Every)
			if at > until {
				break
			}
			node := pool[rng.IntN(len(pool))]
			end = at + draw(rng, r.RestartAfter)
			s.Crashes = append(s.Crashes, Crash{Rule: r.Rule, Node: node, At: at, Restart: end})
		}
	}
	for _, r := range parts {
		if err := checkGap(r.Rule, r.Every, r.HealAfter); err != nil {
			return Schedule{}, err
		}
		if len(r.Groups) == 0 && len(nodes) < 2 {
			return Schedule{}, fmt.Errorf("faults: rule %d: a partition needs at least 2 nodes", r.Rule)
		}
		rng := stream(seeds, r.Rule)
		for end := vtime.Time(0); ; {
			at := end + draw(rng, r.Every)
			if at > until {
				break
			}
			groups := r.Groups
			if len(groups) == 0 {
				groups = splitTwo(rng, nodes)
			}
			end = at + draw(rng, r.HealAfter)
			s.Splits = append(s.Splits, Split{Rule: r.Rule, At: at, Heal: end, Groups: groups})
		}
	}

	sort.SliceStable(s.Crashes, func(i, j int) bool {
		return before(s.Crashes[i].At, s.Crashes[i].Rule, s.Crashes[j].At, s.Crashes[j].Rule)
	})
	sort.SliceStable(s.Splits, func(i, j int) bool { return before(s.Splits[i].At, s.Splits[i].Rule, s.Splits[j].At, s.Splits[j].Rule) })

	// Keep a crash only if its node is up by then. A restart at the same time runs first, since it was scheduled first.
	upAt := map[string]vtime.Time{}
	kept := s.Crashes[:0]
	for _, c := range s.Crashes {
		if c.At >= upAt[c.Node] {
			kept = append(kept, c)
			upAt[c.Node] = c.Restart
		}
	}
	s.Crashes = kept
	return s, nil
}

// Cut reports whether a message sent from one node to another at time now crosses a partition, and the rule
// that cut it. Names in no group, such as clients, are never cut.
func (s Schedule) Cut(now vtime.Time, from, to string) (int, bool) {
	for _, sp := range s.Splits {
		if now < sp.At || now >= sp.Heal {
			continue
		}
		a, b := groupOf(sp.Groups, from), groupOf(sp.Groups, to)
		if a >= 0 && b >= 0 && a != b {
			return sp.Rule, true
		}
	}
	return 0, false
}

func stream(seeds *seed.Source, rule int) *rand.Rand {
	return seeds.Stream(fmt.Sprintf("faults/rule/%d", rule))
}

// splitTwo shuffles the nodes and cuts them into two non-empty groups, each kept in node order.
func splitTwo(rng *rand.Rand, nodes []string) [][]string {
	perm := rng.Perm(len(nodes))
	k := 1 + rng.IntN(len(nodes)-1)
	pick := func(idx []int) []string {
		idx = append([]int(nil), idx...)
		sort.Ints(idx)
		out := make([]string, len(idx))
		for i, j := range idx {
			out[i] = nodes[j]
		}
		return out
	}
	return [][]string{pick(perm[:k]), pick(perm[k:])}
}

func groupOf(groups [][]string, name string) int {
	for i, g := range groups {
		for _, n := range g {
			if n == name {
				return i
			}
		}
	}
	return -1
}

func before(atA vtime.Time, ruleA int, atB vtime.Time, ruleB int) bool {
	if atA != atB {
		return atA < atB
	}
	return ruleA < ruleB
}

// draw picks a time in sp, both ends included.
func draw(rng *rand.Rand, sp Span) vtime.Time {
	if sp.Max == sp.Min {
		return sp.Min
	}
	return sp.Min + vtime.Time(rng.Int64N(int64(sp.Max-sp.Min)+1))
}

// checkGap refuses a gap that could be 0, which would plan forever, and any backwards or negative range.
func checkGap(rule int, every, length Span) error {
	for _, sp := range []Span{every, length} {
		if sp.Min < 0 || sp.Max < sp.Min {
			return fmt.Errorf("faults: rule %d: range %d-%d is negative or backwards", rule, sp.Min, sp.Max)
		}
	}
	if every.Min == 0 {
		return fmt.Errorf("faults: rule %d: every must start above 0", rule)
	}
	return nil
}
