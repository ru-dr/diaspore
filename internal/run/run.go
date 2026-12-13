// Package run runs one seed of one config from start to finish (CP13, ADR 0019). Every command that
// runs a simulation, such as run, replay, check-determinism, and the sweeps, goes through Seed.
package run

import (
	"errors"
	"fmt"
	"io"

	"github.com/ru-dr/diaspore/internal/capitulum"
	"github.com/ru-dr/diaspore/internal/check"
	"github.com/ru-dr/diaspore/internal/config"
	"github.com/ru-dr/diaspore/internal/faults"
	"github.com/ru-dr/diaspore/internal/floret"
	"github.com/ru-dr/diaspore/internal/lockstep"
	"github.com/ru-dr/diaspore/internal/network"
	"github.com/ru-dr/diaspore/internal/seed"
	"github.com/ru-dr/diaspore/internal/sim"
	"github.com/ru-dr/diaspore/internal/trace"
	"github.com/ru-dr/diaspore/internal/vtime"
	"github.com/ru-dr/diaspore/internal/workload"
)

// ErrNotBuilt means the config asks for something a later checkpoint adds. A run never silently skips part of a config.
var ErrNotBuilt = errors.New("not built yet")

// Options says where a run's outputs go. The zero Options keeps only the trace hash.
type Options struct {
	Trace   *trace.Writer                 // nil: the trace is hashed but not kept
	Stderr  func(node string) io.Writer   // where each floret's stderr goes, across restarts; nil keeps only the tail
	History io.Writer                     // gets history.jsonl when the config has a workload; nil keeps it in Result only
	Wrap    func(sim.Handler) sim.Handler // wraps the lockstep handler, such as metrics.Hook for sweep timing (CP25b); nil: none
}

// Result is how a run ended.
type Result struct {
	Sim       sim.Result
	Stats     lockstep.Stats
	TraceHash string           // 64 lowercase hex characters (ADR 0014)
	History   []workload.Entry // one entry per client request, in the order they finished (ADR 0021); nil without a workload
	Checks    []check.Result   // one per checker in the config, in config order (ADR 0024)
}

// Failed reports whether any checker found a violation.
func (r Result) Failed() bool {
	for _, c := range r.Checks {
		if !c.Passed() {
			return true
		}
	}
	return false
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
	sched, err := plan(cfg, seeds)
	if err != nil {
		return Result{}, err
	}
	net.SetCut(sched.Cut)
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
	// The driver hands client events to the workload, and the workload sends through the driver, so each needs the other.
	var w *workload.Workload
	dc := lockstep.Config{Capitulum: c, Route: net.Route, Trace: tw}
	if cfg.Workload != nil {
		dc.OnClient = func(s *sim.Sim, ev sim.Event) error { return w.Handle(s, ev) }
	}
	d, err := lockstep.New(dc)
	if err != nil {
		return Result{}, err
	}
	if cfg.Workload != nil {
		w, err = workload.New(workload.Config{
			Clients: cfg.Workload.Clients, Ops: cfg.Workload.Ops, Nodes: c.Names(),
			Seeds: seeds, Send: d.Send, History: opt.History,
		})
		if err != nil {
			return Result{}, err
		}
		if err := c.AddClients(w.Names()...); err != nil {
			return Result{}, err
		}
	}

	limit := vtime.Time(cfg.Run.Duration)
	loop := sim.New(limit)
	events := make([]sim.Event, 0, len(c.Names())+2*len(sched.Crashes)+2*len(sched.Splits))
	for _, n := range c.Names() {
		events = append(events, sim.NewStart(0, n))
	}
	// The whole fault schedule goes in before the run starts, so at any time it comes before the florets' own events.
	for _, cr := range sched.Crashes {
		events = append(events, sim.NewCrash(cr.At, cr.Node), sim.NewStart(cr.Restart, cr.Node))
	}
	for _, sp := range sched.Splits {
		events = append(events, sim.NewPartition(sp.At, sp.Rule, sp.Groups), sim.NewHeal(sp.Heal, sp.Rule, sp.Groups))
	}
	for _, ev := range events {
		if err := loop.Schedule(ev); err != nil {
			c.Close()
			return Result{}, err
		}
	}
	// Clients start after every node's Start, so same-time ordering puts the nodes first (ADR 0022).
	if w != nil {
		if err := w.Start(loop); err != nil {
			return Result{}, err
		}
	}
	var handle sim.Handler = d.Handle
	if opt.Wrap != nil {
		handle = opt.Wrap(handle)
	}
	res, runErr := loop.Run(handle)
	closeErr := c.Close()
	var finishErr error
	if w != nil && runErr == nil {
		end := loop.Now()
		if res.Reason == sim.StopTimeLimit {
			end = limit
		}
		finishErr = w.Finish(end)
	}
	out := Result{Sim: res, Stats: d.Stats, TraceHash: tw.Sum()}
	if w != nil {
		out.History = w.Entries()
	}
	// Checkers read the whole history, so they run only when the run finished and every request has its line.
	if runErr == nil && closeErr == nil && finishErr == nil && len(cfg.Checkers) > 0 {
		if out.Checks, err = check.Run(cfg.Checkers, out.History); err != nil {
			return out, err
		}
	}
	if runErr != nil {
		return out, runErr
	}
	if closeErr != nil {
		return out, closeErr
	}
	if finishErr != nil {
		return out, finishErr
	}
	return out, tw.Err()
}

// supported refuses the parts of a config that later checkpoints build.
func supported(cfg *config.Config) error {
	for i, name := range cfg.Checkers {
		if name == config.CheckLinearizability {
			return fmt.Errorf("run: checkers[%d]: %s is %w (CP21)", i, name, ErrNotBuilt)
		}
	}
	return nil
}

func span(r config.Range) network.Span {
	return network.Span{Min: vtime.Time(r.Min), Max: vtime.Time(r.Max)}
}

func fspan(r *config.Range) faults.Span {
	return faults.Span{Min: vtime.Time(r.Min), Max: vtime.Time(r.Max)}
}

// plan draws the crash and partition schedule from the seed (CP15, ADR 0026).
func plan(cfg *config.Config, seeds *seed.Source) (faults.Schedule, error) {
	var crashes []faults.CrashRule
	var parts []faults.PartitionRule
	for i, f := range cfg.Faults {
		switch f.Fault {
		case config.FaultCrash:
			crashes = append(crashes, faults.CrashRule{Rule: i, Every: fspan(f.Every), RestartAfter: fspan(f.RestartAfter), Nodes: f.Nodes})
		case config.FaultPartition:
			parts = append(parts, faults.PartitionRule{Rule: i, Every: fspan(f.Every), HealAfter: fspan(f.HealAfter), Groups: f.Groups})
		}
	}
	return faults.Plan(seeds, cfg.NodeNames(), vtime.Time(cfg.Run.Duration), crashes, parts)
}

// rules turns the message faults in the config into network rules. A delay with no chance always fires.
// A crash or partition rule gets an empty placeholder, so every trace line names a rule by its config position.
func rules(fs []config.Fault) []network.Rule {
	var out []network.Rule
	for _, f := range fs {
		if f.Fault == config.FaultCrash || f.Fault == config.FaultPartition {
			out = append(out, network.Rule{})
			continue
		}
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
