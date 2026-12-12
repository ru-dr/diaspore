// Package run runs one seed of one config from start to finish (CP13, ADR 0019). Every command that
// runs a simulation, such as run, replay, check-determinism, and the sweeps, goes through Seed.
package run

import (
	"errors"
	"fmt"
	"io"

	"github.com/ru-dr/diaspore/internal/capitulum"
	"github.com/ru-dr/diaspore/internal/config"
	"github.com/ru-dr/diaspore/internal/floret"
	"github.com/ru-dr/diaspore/internal/lockstep"
	"github.com/ru-dr/diaspore/internal/network"
	"github.com/ru-dr/diaspore/internal/seed"
	"github.com/ru-dr/diaspore/internal/sim"
	"github.com/ru-dr/diaspore/internal/trace"
	"github.com/ru-dr/diaspore/internal/vtime"
)

// ErrNotBuilt means the config asks for something a later checkpoint adds. A run never silently skips part of a config.
var ErrNotBuilt = errors.New("not built yet")

// Options says where a run's outputs go. The zero Options keeps only the trace hash.
type Options struct {
	Trace  *trace.Writer               // nil: the trace is hashed but not kept
	Stderr func(node string) io.Writer // where each floret's stderr goes, across restarts; nil keeps only the tail
}

// Result is how a run ended.
type Result struct {
	Sim       sim.Result
	Stats     lockstep.Stats
	TraceHash string // 64 lowercase hex characters (ADR 0014)
}

// Seed runs cfg with master seed s: every node starts at time 0 and the run lasts cfg.Run.Duration of virtual time.
func Seed(cfg *config.Config, s uint64, opt Options) (Result, error) {
	if err := supported(cfg); err != nil {
		return Result{}, err
	}
	seeds := seed.NewSource(s)
	net, err := network.New(seeds, span(cfg.Network.Delay), rules(cfg.Faults))
	if err != nil {
		return Result{}, err
	}
	argv := cfg.Argv()
	launch := func(name string) (capitulum.Node, error) {
		fc := floret.Config{Name: name, Command: argv, Dir: cfg.Dir, Timeout: cfg.Nodes.Timeout}
		if opt.Stderr != nil {
			fc.Stderr = opt.Stderr(name)
		}
		return floret.Start(fc)
	}
	c, err := capitulum.New(cfg.NodeNames(), launch, seeds)
	if err != nil {
		return Result{}, err
	}
	tw := opt.Trace
	if tw == nil {
		tw = trace.New(io.Discard)
	}
	d, err := lockstep.New(lockstep.Config{Capitulum: c, Route: net.Route, Trace: tw})
	if err != nil {
		return Result{}, err
	}

	loop := sim.New(vtime.Time(cfg.Run.Duration))
	for _, n := range c.Names() {
		if err := loop.Schedule(sim.NewStart(0, n)); err != nil {
			return Result{}, err
		}
	}
	res, runErr := loop.Run(d.Handle)
	closeErr := c.Close()
	out := Result{Sim: res, Stats: d.Stats, TraceHash: tw.Sum()}
	if runErr != nil {
		return out, runErr
	}
	if closeErr != nil {
		return out, closeErr
	}
	return out, tw.Err()
}

// supported refuses the parts of a config that later checkpoints build.
func supported(cfg *config.Config) error {
	if cfg.Workload != nil {
		return fmt.Errorf("run: workload: %w (CP16)", ErrNotBuilt)
	}
	if len(cfg.Checkers) > 0 {
		return fmt.Errorf("run: checkers: %w (CP18, CP21)", ErrNotBuilt)
	}
	for i, f := range cfg.Faults {
		if f.Fault == config.FaultCrash {
			return fmt.Errorf("run: faults[%d]: crash schedules are %w (CP15)", i, ErrNotBuilt)
		}
	}
	return nil
}

func span(r config.Range) network.Span {
	return network.Span{Min: vtime.Time(r.Min), Max: vtime.Time(r.Max)}
}

// rules turns the message faults in the config into network rules. A delay with no chance always fires.
// Trace lines name a rule by its network position, which equals its config position only while every fault
// is a message fault; CP15 must keep the two in step when crash rules are allowed.
func rules(faults []config.Fault) []network.Rule {
	var out []network.Rule
	for _, f := range faults {
		r := network.Rule{Fault: f.Fault, From: f.From, To: f.To, Chance: 1}
		if f.Chance != nil {
			r.Chance = *f.Chance
		}
		if f.Amount != nil {
			r.Amount = span(*f.Amount)
		}
		out = append(out, r)
	}
	return out
}
