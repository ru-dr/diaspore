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

// Capitulum holds the nodes of one run, by name, in a fixed order.
type Capitulum struct {
	names  []string
	launch Launcher
	seeds  *seed.Source
	up     map[string]Node              // running nodes; a name missing here is down
	stored map[string]map[string]string // durable state per node, kept across crashes (CP11 fills it)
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
		names:  append([]string(nil), names...),
		launch: launch,
		seeds:  seeds,
		up:     make(map[string]Node, len(names)),
		stored: make(map[string]map[string]string, len(names)),
	}
	for _, n := range names {
		c.stored[n] = map[string]string{}
	}
	return c, nil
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

// Start launches a fresh node and sends it init at time t. It is also how a crashed node restarts.
func (c *Capitulum) Start(name string, t vtime.Time) (*protocol.Done, error) {
	if err := c.known(name); err != nil {
		return nil, err
	}
	if c.Up(name) {
		return nil, fmt.Errorf("capitulum: %s is already running", name)
	}
	node, err := c.launch(name)
	if err != nil {
		return nil, err
	}
	init := protocol.NewInit(name, c.peers(name), c.randSeed(name), t, copyMap(c.stored[name]))
	done, err := node.SendInit(init)
	if err != nil {
		node.Kill()
		return nil, err
	}
	c.up[name] = node
	return done, nil
}

// Send hands one message or timer event to a running node and returns its one reply.
func (c *Capitulum) Send(name string, event any) (*protocol.Done, error) {
	if err := c.known(name); err != nil {
		return nil, err
	}
	node, ok := c.up[name]
	if !ok {
		return nil, fmt.Errorf("capitulum: %s: %w", name, ErrDown)
	}
	return node.Send(event)
}

// Crash kills a running node at once. Its stored state is kept for the restart.
func (c *Capitulum) Crash(name string) error {
	if err := c.known(name); err != nil {
		return err
	}
	node, ok := c.up[name]
	if !ok {
		return fmt.Errorf("capitulum: %s: %w", name, ErrDown)
	}
	delete(c.up, name)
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
