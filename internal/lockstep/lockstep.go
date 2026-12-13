// Package lockstep connects the CP4 loop to the capitulum: one event, one reply, apply it, repeat (CP9).
package lockstep

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/ru-dr/diaspore/internal/capitulum"
	"github.com/ru-dr/diaspore/internal/protocol"
	"github.com/ru-dr/diaspore/internal/sim"
	"github.com/ru-dr/diaspore/internal/trace"
	"github.com/ru-dr/diaspore/internal/vtime"
)

// Router decides when, and whether, one send arrives, and reports any fault it applied as trace lines
// without Step. network.Network.Route is the real one (CP6).
type Router func(now vtime.Time, from string, s protocol.Send) ([]sim.Event, []trace.Line)

// Fixed delivers every send exactly delay microseconds later, with no faults. Tests use it.
func Fixed(delay vtime.Time) Router {
	return func(now vtime.Time, from string, s protocol.Send) ([]sim.Event, []trace.Line) {
		return []sim.Event{sim.NewMessage(now+delay, s.To, from, string(s.Body))}, nil
	}
}

type Config struct {
	Capitulum *capitulum.Capitulum
	Route     Router                                         // nil means Fixed(0)
	OnClient  func(s *sim.Sim, ev sim.Event) error           // messages addressed to clients; nil drops them
	OnLog     func(now vtime.Time, node string, line string) // log lines from replies
	Trace     *trace.Writer                                  // one line per floret reply (CP5); nil writes no trace
}

// Stats counts what the driver did, for tests and the CP25 metrics.
type Stats struct {
	Events        int // every event handled
	Starts        int // starts and restarts
	Crashes       int
	Partitions    int // partitions that started (CP15)
	Messages      int // messages delivered to a floret
	Dropped       int // messages to a node that was down (ADR 0010)
	Timers        int // timers that fired
	TimersSkipped int // timer events for a timer that was cancelled, replaced, or wiped
	ClientEvents  int // messages handed to OnClient
}

// Driver is the CP9 handler. Pass its Handle method to sim.Run.
type Driver struct {
	cfg   Config
	nodes map[string]bool
	Stats Stats
}

func New(cfg Config) (*Driver, error) {
	if cfg.Capitulum == nil {
		return nil, errors.New("lockstep: a capitulum is required")
	}
	if cfg.Route == nil {
		cfg.Route = Fixed(0)
	}
	d := &Driver{cfg: cfg, nodes: map[string]bool{}}
	for _, n := range cfg.Capitulum.Names() {
		d.nodes[n] = true
	}
	return d, nil
}

// Handle does one event and schedules everything its reply causes. It satisfies sim.Handler.
func (d *Driver) Handle(s *sim.Sim, ev sim.Event) error {
	d.Stats.Events++
	now := s.Now()
	c := d.cfg.Capitulum

	var eff capitulum.Effects
	var err error
	switch ev.Kind {
	case sim.EventStart:
		d.Stats.Starts++
		eff, err = c.Start(ev.Node, now)
	case sim.EventMessage:
		if !d.nodes[ev.Node] {
			return d.client(s, ev)
		}
		msg := protocol.NewMessage(now, ev.Message.From, json.RawMessage(ev.Message.Body))
		eff, err = c.Send(ev.Node, now, msg)
		if errors.Is(err, capitulum.ErrDown) {
			// A message to a crashed node is lost, like one sent to a dead machine.
			d.Stats.Dropped++
			return d.trace(trace.Line{Kind: trace.KindLost, Time: now, Node: ev.Node, From: ev.Message.From, Body: json.RawMessage(ev.Message.Body)})
		}
		d.Stats.Messages++
	case sim.EventTimer:
		var fired bool
		eff, fired, err = c.FireTimer(ev.Node, ev.Timer.ID, ev.Timer.Gen, now)
		if fired {
			d.Stats.Timers++
		} else if err == nil {
			d.Stats.TimersSkipped++
		}
	case sim.EventCrash:
		err = c.Crash(ev.Node)
		if errors.Is(err, capitulum.ErrDown) {
			// Crashing a node that is already down changes nothing.
			return nil
		}
		if err == nil && d.cfg.Trace != nil {
			err = d.cfg.Trace.Crash(d.Stats.Events, now, ev.Node)
		}
		d.Stats.Crashes++
	case sim.EventClientTimeout:
		return d.client(s, ev)
	case sim.EventPartition, sim.EventHeal:
		// The network cuts messages by the planned schedule; this event only marks it in the trace (ADR 0026).
		kind := trace.KindHeal
		if ev.Kind == sim.EventPartition {
			kind = trace.KindPartition
			d.Stats.Partitions++
		}
		rule := ev.Partition.Rule
		return d.trace(trace.Line{Kind: kind, Time: now, Rule: &rule, Groups: ev.Partition.Groups})
	default:
		return fmt.Errorf("lockstep: event at %d for %q has unknown kind %v", ev.Time, ev.Node, ev.Kind)
	}
	if err != nil {
		return err
	}
	// Only a floret reply makes a step line. A skipped timer sends nothing, so it has none (ADR 0014).
	if d.cfg.Trace != nil && eff.Reply != nil {
		if err := d.cfg.Trace.Step(d.Stats.Events, now, ev.Node, eff.Event, eff.Reply); err != nil {
			return err
		}
	}
	return d.schedule(s, ev.Node, eff)
}

// schedule turns a reply's Effects into events, in the order ADR 0013 gives: timers, then sends, then logs.
func (d *Driver) schedule(s *sim.Sim, node string, eff capitulum.Effects) error {
	for _, t := range eff.Timers {
		if err := s.Schedule(sim.NewTimer(t.At, t.Node, t.ID, t.Gen)); err != nil {
			return err
		}
	}
	for _, send := range eff.Sends {
		if err := d.Send(s, node, send); err != nil {
			return err
		}
	}
	if d.cfg.OnLog != nil {
		for _, line := range eff.Logs {
			d.cfg.OnLog(s.Now(), node, line)
		}
	}
	return nil
}

// Send routes one message through the Router, writes a trace line for every fault it applied, and schedules
// what arrives. Replies use it, and so does the workload for client requests (CP16), so both meet the same
// network. Lines written before the first event, such as for a client's first request, carry step 0.
func (d *Driver) Send(s *sim.Sim, from string, msg protocol.Send) error {
	events, faults := d.cfg.Route(s.Now(), from, msg)
	for _, l := range faults {
		if err := d.trace(l); err != nil {
			return err
		}
	}
	for _, e := range events {
		if err := s.Schedule(e); err != nil {
			return err
		}
	}
	return nil
}

// client hands a message addressed to a client to the workload, or drops it when there is none yet.
func (d *Driver) client(s *sim.Sim, ev sim.Event) error {
	d.Stats.ClientEvents++
	if d.cfg.OnClient == nil {
		return nil
	}
	return d.cfg.OnClient(s, ev)
}

// trace writes one line for the current step, if there is a trace.
func (d *Driver) trace(l trace.Line) error {
	if d.cfg.Trace == nil {
		return nil
	}
	l.Step = d.Stats.Events
	return d.cfg.Trace.Write(l)
}
