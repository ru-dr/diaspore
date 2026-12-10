// Package network is the simulated network: it decides when, and whether, each send arrives (CP6, CP14, ADR 0018).
// It holds a base delay range and the message fault rules, and draws every choice from the run's seed.
package network

import (
	"fmt"
	"math/rand/v2"

	"github.com/ru-dr/diaspore/internal/protocol"
	"github.com/ru-dr/diaspore/internal/seed"
	"github.com/ru-dr/diaspore/internal/sim"
	"github.com/ru-dr/diaspore/internal/trace"
	"github.com/ru-dr/diaspore/internal/vtime"
)

// Span is a range of virtual time to draw from, both ends included.
type Span struct {
	Min, Max vtime.Time
}

// Rule is one message fault. It applies to a send when From and To match, each empty meaning any name,
// and then fires with probability Chance.
type Rule struct {
	Fault  string // trace.KindDelay, trace.KindDrop, or trace.KindDuplicate
	From   []string
	To     []string
	Chance float64
	Amount Span // delay only: the extra delay added when it fires
}

// Network routes sends. Pass its Route method to lockstep as the Router.
type Network struct {
	base  Span
	delay *rand.Rand
	rules []rule
}

type rule struct {
	Rule
	index int
	rng   *rand.Rand
}

// New makes a network with base delay range base. Each rule draws from its own stream, network/rule/<index>,
// so adding a rule at the end never changes what the earlier ones do.
func New(seeds *seed.Source, base Span, rules []Rule) (*Network, error) {
	if err := checkSpan(base); err != nil {
		return nil, fmt.Errorf("network: base delay: %w", err)
	}
	n := &Network{base: base, delay: seeds.Stream("network/delay")}
	for i, r := range rules {
		switch r.Fault {
		case trace.KindDelay:
			if err := checkSpan(r.Amount); err != nil {
				return nil, fmt.Errorf("network: rule %d: %w", i, err)
			}
		case trace.KindDrop, trace.KindDuplicate:
		default:
			return nil, fmt.Errorf("network: rule %d: %q is not a message fault", i, r.Fault)
		}
		if !(r.Chance >= 0 && r.Chance <= 1) {
			return nil, fmt.Errorf("network: rule %d: chance %v is not from 0 to 1", i, r.Chance)
		}
		n.rules = append(n.rules, rule{Rule: r, index: i, rng: seeds.Stream(fmt.Sprintf("network/rule/%d", i))})
	}
	return n, nil
}

// Route decides what happens to one send at time now. It returns a message event for every copy that
// arrives and a trace line for every fault that fired, without Step, which the caller fills in.
//
// Each copy starts with a base delay. Then the rules that match run in config order: drop removes the copy,
// delay adds to its delay, and duplicate adds a copy with its own base delay, which only later rules see.
// A matching rule draws once per copy whether it fires or not, so its stream stays in step.
func (n *Network) Route(now vtime.Time, from string, s protocol.Send) ([]sim.Event, []trace.Line) {
	copies := []vtime.Time{draw(n.delay, n.base)}
	var lines []trace.Line
	for i := range n.rules {
		r := &n.rules[i]
		if !match(r.From, from) || !match(r.To, s.To) {
			continue
		}
		next := make([]vtime.Time, 0, len(copies))
		for _, off := range copies {
			fired := r.rng.Float64() < r.Chance
			switch {
			case !fired:
				next = append(next, off)
			case r.Fault == trace.KindDrop:
				lines = append(lines, n.line(trace.KindDrop, r.index, now, from, s, nil))
			case r.Fault == trace.KindDelay:
				off += draw(r.rng, r.Amount)
				next = append(next, off)
				at := now + off
				lines = append(lines, n.line(trace.KindDelay, r.index, now, from, s, &at))
			case r.Fault == trace.KindDuplicate:
				extra := draw(r.rng, n.base)
				next = append(next, off, extra)
				at := now + extra
				lines = append(lines, n.line(trace.KindDuplicate, r.index, now, from, s, &at))
			}
		}
		copies = next
	}
	events := make([]sim.Event, 0, len(copies))
	for _, off := range copies {
		events = append(events, sim.NewMessage(now+off, s.To, from, string(s.Body)))
	}
	return events, lines
}

func (n *Network) line(kind string, rule int, now vtime.Time, from string, s protocol.Send, at *vtime.Time) trace.Line {
	return trace.Line{Kind: kind, Time: now, Node: s.To, From: from, Rule: &rule, Arrive: at, Body: s.Body}
}

// draw picks a time in sp, both ends included.
func draw(rng *rand.Rand, sp Span) vtime.Time {
	if sp.Max == sp.Min {
		return sp.Min
	}
	return sp.Min + vtime.Time(rng.Int64N(int64(sp.Max-sp.Min)+1))
}

func match(names []string, name string) bool {
	if len(names) == 0 {
		return true
	}
	for _, n := range names {
		if n == name {
			return true
		}
	}
	return false
}

func checkSpan(sp Span) error {
	if sp.Min < 0 || sp.Max < sp.Min {
		return fmt.Errorf("range %d-%d is negative or backwards", sp.Min, sp.Max)
	}
	return nil
}
