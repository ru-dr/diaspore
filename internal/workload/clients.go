package workload

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"

	"github.com/ru-dr/diaspore/internal/protocol"
	"github.com/ru-dr/diaspore/internal/seed"
	"github.com/ru-dr/diaspore/internal/sim"
	"github.com/ru-dr/diaspore/internal/vtime"
)

// DefaultTimeout is how long a client waits for a reply, in virtual time, before it records the request as unknown.
const DefaultTimeout vtime.Time = 1_000_000

// keyCount is how many keys clients pick from. Few keys means clients collide, which is where bugs show.
const keyCount = 5

// Config describes the clients of one run (ADR 0022).
type Config struct {
	Clients int // clients c1 to cN
	Ops     int // requests sent in the whole run, shared by all clients
	Nodes   []string
	Timeout vtime.Time // zero means DefaultTimeout
	Seeds   *seed.Source
	Send    func(s *sim.Sim, from string, msg protocol.Send) error // the lockstep driver's Send, so requests meet the network
	History io.Writer                                              // gets one JSON line per finished request; nil keeps entries in memory only
}

type client struct {
	name     string
	rng      *rand.Rand
	lastReq  uint64
	inFlight *Entry // nil when the client is not waiting
}

// Workload runs closed-loop clients: each has at most one request waiting, and sends the next as soon as it finishes.
type Workload struct {
	cfg     Config
	clients []*client
	byName  map[string]*client
	sent    int
	entries []Entry
	enc     *json.Encoder
}

func New(cfg Config) (*Workload, error) {
	switch {
	case cfg.Clients < 1:
		return nil, errors.New("workload: need at least 1 client")
	case cfg.Ops < 1:
		return nil, errors.New("workload: need at least 1 op")
	case len(cfg.Nodes) == 0:
		return nil, errors.New("workload: no nodes to send to")
	case cfg.Seeds == nil:
		return nil, errors.New("workload: a seed source is required")
	case cfg.Send == nil:
		return nil, errors.New("workload: a send function is required")
	case cfg.Timeout < 0:
		return nil, errors.New("workload: timeout must not be negative")
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = DefaultTimeout
	}
	w := &Workload{cfg: cfg, byName: map[string]*client{}}
	if cfg.History != nil {
		w.enc = json.NewEncoder(cfg.History)
	}
	for i := 1; i <= cfg.Clients; i++ {
		name := fmt.Sprintf("c%d", i)
		c := &client{name: name, rng: cfg.Seeds.Stream("client/" + name)}
		w.clients = append(w.clients, c)
		w.byName[name] = c
	}
	return w, nil
}

// Names returns the client names in order, for capitulum.AddClients.
func (w *Workload) Names() []string {
	out := make([]string, len(w.clients))
	for i, c := range w.clients {
		out[i] = c.name
	}
	return out
}

// Start sends every client's first request at the current time. Schedule the node starts first.
func (w *Workload) Start(s *sim.Sim) error {
	for _, c := range w.clients {
		if err := w.send(s, c); err != nil {
			return err
		}
	}
	return nil
}

// Handle takes a reply or a timeout for a client. Pass it to the lockstep driver as OnClient.
func (w *Workload) Handle(s *sim.Sim, ev sim.Event) error {
	c := w.byName[ev.Node]
	if c == nil {
		return fmt.Errorf("workload: event for unknown client %q", ev.Node)
	}
	switch ev.Kind {
	case sim.EventMessage:
		return w.reply(s, c, ev.Message.From, ev.Message.Body)
	case sim.EventClientTimeout:
		if c.inFlight == nil || c.inFlight.Req != ev.ClientTimeout.Req {
			return nil // already answered
		}
		if err := w.finish(c, s.Now(), Unknown, c.inFlight.Value); err != nil {
			return err
		}
		return w.send(s, c)
	default:
		return fmt.Errorf("workload: client %s got a %v event", c.name, ev.Kind)
	}
}

// Finish records every request still waiting as unknown, ending at end. Call it once, after the run.
func (w *Workload) Finish(end vtime.Time) error {
	for _, c := range w.clients {
		if c.inFlight != nil {
			if err := w.finish(c, end, Unknown, c.inFlight.Value); err != nil {
				return err
			}
		}
	}
	return nil
}

// Entries returns the history so far, in the order requests finished.
func (w *Workload) Entries() []Entry {
	return append([]Entry(nil), w.entries...)
}

func (w *Workload) send(s *sim.Sim, c *client) error {
	if w.sent >= w.cfg.Ops {
		return nil
	}
	w.sent++
	c.lastReq++
	now := s.Now()

	// The draw order is fixed, so a seed always gives the same requests (ADR 0004).
	op := OpGet
	if c.rng.IntN(2) == 0 {
		op = OpPut
	}
	key := fmt.Sprintf("k%d", c.rng.IntN(keyCount)+1)
	node := w.cfg.Nodes[c.rng.IntN(len(w.cfg.Nodes))]

	req := Request{Op: op, Req: c.lastReq, Key: key}
	if op == OpPut {
		v := fmt.Sprintf("%s-%d", c.name, c.lastReq)
		req.Value = &v
	}
	body, err := json.Marshal(req)
	if err != nil {
		return err
	}
	c.inFlight = &Entry{Client: c.name, Node: node, Req: req.Req, Op: op, Key: key, Value: req.Value, Start: now}

	if err := w.cfg.Send(s, c.name, protocol.Send{To: node, Body: body}); err != nil {
		return err
	}
	return s.Schedule(sim.NewClientTimeout(now+w.cfg.Timeout, c.name, req.Req))
}

func (w *Workload) reply(s *sim.Sim, c *client, from, body string) error {
	var r Reply
	if err := json.Unmarshal([]byte(body), &r); err != nil {
		return fmt.Errorf("workload: %s sent %s a reply that is not valid JSON: %w", from, c.name, err)
	}
	e := c.inFlight
	if e == nil || r.Req != e.Req {
		return nil // late or duplicated (ADR 0021)
	}
	var out Outcome
	value := e.Value
	switch {
	case r.Op == ReplyPutOK && e.Op == OpPut:
		out = OK
	case r.Op == ReplyGetOK && e.Op == OpGet:
		out, value = OK, r.Value
	case r.Op == ReplyError:
		out = Fail
	default:
		return fmt.Errorf("workload: %s answered %s's %s request %d with %q", from, c.name, e.Op, e.Req, r.Op)
	}
	if err := w.finish(c, s.Now(), out, value); err != nil {
		return err
	}
	return w.send(s, c)
}

func (w *Workload) finish(c *client, end vtime.Time, out Outcome, value *string) error {
	e := *c.inFlight
	c.inFlight = nil
	e.End, e.Outcome, e.Value = end, out, value
	if e.Op == OpGet && out != OK {
		e.Value = nil
	}
	w.entries = append(w.entries, e)
	if w.enc != nil {
		return w.enc.Encode(e)
	}
	return nil
}
