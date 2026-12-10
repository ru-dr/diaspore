// Package capitulum holds every floret in one run and is the loop's only way to reach them (CP9, ADR 0012).
package capitulum

import (
	"errors"
	"fmt"

	"github.com/ru-dr/diaspore/internal/protocol"
	"github.com/ru-dr/diaspore/internal/seed"
	"github.com/ru-dr/diaspore/internal/vtime"
)

// Node is one floret as the loop sees it. *floret.Process satisfies it as it is.
type Node interface {
	// SendInit starts or restarts the floret with init.
	SendInit(protocol.Init) (*protocol.Done, error)
	// Send hands it one message or timer event.
	Send(event any) (*protocol.Done, error)
	// Kill crashes it at once.
	Kill() error
	// Close stops it at the end of a run.
	Close() error
}

// Launcher starts a fresh node for name. It is called on every start and every restart.
type Launcher func(name string) (Node, error)

// ErrDown is returned when an event is sent to a node that is not running.
var ErrDown = errors.New("node is down")

// Effects is what the loop must schedule after one reply, in PROTOCOL.md 5.2 order (ADR 0013).
type Effects struct {
	Timers []TimerSet      // timers to schedule, in listed order
	Sends  []protocol.Send // messages for the simulated network, in listed order
	Logs   []string        // lines for the trace

	Event any            // the event the floret was sent: protocol.Init, Message, or Timer, for the trace (CP5)
	Reply *protocol.Done // the reply it sent back, for the trace (CP5)
}

// Capitulum holds the nodes of one run, by name, in a fixed order.
type Capitulum struct {
	names   []string
	launch  Launcher
	seeds   *seed.Source
	up      map[string]Node              // running nodes; a name missing here is down
	stored  map[string]map[string]string // durable state per node, kept across crashes (CP11)
	timers  map[string]map[string]uint64 // pending timer generation per node and timer id (CP10)
	nextGen uint64                       // last timer generation handed out; only ever goes up
	clients map[string]bool              // client names florets may send to (CP16 registers them)
}

// New makes a capitulum for the given node names, kept in the order given.
func New(names []string, launch Launcher, seeds *seed.Source) (*Capitulum, error) {
	if len(names) == 0 {
		return nil, errors.New("capitulum: no nodes")
	}
	if launch == nil || seeds == nil {
		return nil, errors.New("capitulum: a launcher and a seed source are required")
	}
	seen := make(map[string]bool, len(names))
	for _, n := range names {
		if n == "" {
			return nil, errors.New("capitulum: empty node name")
		}
		if seen[n] {
			return nil, fmt.Errorf("capitulum: node %q listed twice", n)
		}
		seen[n] = true
	}
	c := &Capitulum{
		names:   append([]string(nil), names...),
		launch:  launch,
		seeds:   seeds,
		up:      make(map[string]Node, len(names)),
		stored:  make(map[string]map[string]string, len(names)),
		timers:  make(map[string]map[string]uint64, len(names)),
		clients: make(map[string]bool),
	}
	for _, n := range names {
		c.stored[n] = map[string]string{}
		c.timers[n] = map[string]uint64{}
	}
	return c, nil
}

// AddClients registers client names that florets may send to. They must not clash with node names.
func (c *Capitulum) AddClients(names ...string) error {
	for _, n := range names {
		if n == "" {
			return errors.New("capitulum: empty client name")
		}
		if c.known(n) == nil {
			return fmt.Errorf("capitulum: client %q has the same name as a node", n)
		}
		c.clients[n] = true
	}
	return nil
}

// Names returns the node names in their fixed order.
func (c *Capitulum) Names() []string {
	return append([]string(nil), c.names...)
}

// Up reports whether a node is running.
func (c *Capitulum) Up(name string) bool {
	_, ok := c.up[name]
	return ok
}

// Start launches a fresh node, sends it init at time t, and applies its reply. It is also how a crashed node restarts.
func (c *Capitulum) Start(name string, t vtime.Time) (Effects, error) {
	if err := c.known(name); err != nil {
		return Effects{}, err
	}
	if c.Up(name) {
		return Effects{}, fmt.Errorf("capitulum: %s is already running", name)
	}
	node, err := c.launch(name)
	if err != nil {
		return Effects{}, err
	}
	init := protocol.NewInit(name, c.peers(name), c.randSeed(name), t, copyMap(c.stored[name]))
	done, err := node.SendInit(init)
	if err != nil {
		node.Kill()
		return Effects{}, err
	}
	c.up[name] = node
	return c.apply(name, t, init, done)
}

// Send hands one message or timer event to a running node at time now and applies its reply.
func (c *Capitulum) Send(name string, now vtime.Time, event any) (Effects, error) {
	if err := c.known(name); err != nil {
		return Effects{}, err
	}
	node, ok := c.up[name]
	if !ok {
		return Effects{}, fmt.Errorf("capitulum: %s: %w", name, ErrDown)
	}
	done, err := node.Send(event)
	if err != nil {
		return Effects{}, err
	}
	return c.apply(name, now, event, done)
}

// Crash kills a running node at once. Its timers are cancelled and its stored state is kept (ADR 0010).
func (c *Capitulum) Crash(name string) error {
	if err := c.known(name); err != nil {
		return err
	}
	node, ok := c.up[name]
	if !ok {
		return fmt.Errorf("capitulum: %s: %w", name, ErrDown)
	}
	delete(c.up, name)
	c.timers[name] = map[string]uint64{}
	return node.Kill()
}

// Close stops every running node in name order and returns the first error.
func (c *Capitulum) Close() error {
	var first error
	for _, n := range c.names {
		node, ok := c.up[n]
		if !ok {
			continue
		}
		delete(c.up, n)
		if err := node.Close(); err != nil && first == nil {
			first = err
		}
	}
	return first
}

// apply checks a reply's sends, then merges store, cancels timers and sets timers, in PROTOCOL.md 5.2 order.
func (c *Capitulum) apply(name string, now vtime.Time, event any, d *protocol.Done) (Effects, error) {
	// Check every target before changing any state, so a bad reply leaves nothing half applied.
	for _, s := range d.Send {
		if err := c.checkTarget(name, s.To); err != nil {
			return Effects{}, err
		}
	}
	c.applyStore(name, d.Store)
	c.cancelTimers(name, d.CancelTimers)
	return Effects{
		Timers: c.setTimers(name, now, d.SetTimers),
		Sends:  append([]protocol.Send(nil), d.Send...),
		Logs:   append([]string(nil), d.Log...),
		Event:  event,
		Reply:  d,
	}, nil
}

// checkTarget enforces PROTOCOL.md section 8: no sends to yourself or to a name that is not in the run.
func (c *Capitulum) checkTarget(from, to string) error {
	if to == from {
		return fmt.Errorf("floret %s: send to itself, use a timer instead", from)
	}
	if c.known(to) != nil && !c.clients[to] {
		return fmt.Errorf("floret %s: send to unknown name %q", from, to)
	}
	return nil
}

// known checks that name is a node of this run.
func (c *Capitulum) known(name string) error {
	for _, n := range c.names {
		if n == name {
			return nil
		}
	}
	return fmt.Errorf("capitulum: unknown node %q", name)
}

// peers returns every other node, in the fixed order, never the node itself.
func (c *Capitulum) peers(name string) []string {
	out := make([]string, 0, len(c.names)-1)
	for _, n := range c.names {
		if n != name {
			out = append(out, n)
		}
	}
	return out
}

// randSeed draws this node's next seed from its own stream, masked so JavaScript reads it exactly (ADR 0009).
func (c *Capitulum) randSeed(name string) int64 {
	return int64(c.seeds.Stream("floret/"+name).Uint64() & protocol.MaxInt)
}

// copyMap returns a copy, so an init never shares memory with the capitulum's stored state.
func copyMap(m map[string]string) map[string]string {
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}
