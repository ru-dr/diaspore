package workload

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/ru-dr/diaspore/internal/capitulum"
	"github.com/ru-dr/diaspore/internal/lockstep"
	"github.com/ru-dr/diaspore/internal/network"
	"github.com/ru-dr/diaspore/internal/protocol"
	"github.com/ru-dr/diaspore/internal/seed"
	"github.com/ru-dr/diaspore/internal/sim"
	"github.com/ru-dr/diaspore/internal/trace"
	"github.com/ru-dr/diaspore/internal/vtime"
)

// kvNode is an in-memory floret. Every node shares one store, so it behaves like a perfect key-value service.
// answer decides the reply to each request; returning nil sends nothing.
type kvNode struct {
	answer func(Request) *Reply
}

func (k *kvNode) SendInit(protocol.Init) (*protocol.Done, error) {
	v := protocol.Version
	return &protocol.Done{Type: protocol.TypeDone, Protocol: &v}, nil
}

func (k *kvNode) Send(e protocol.Event) (*protocol.Done, error) {
	done := &protocol.Done{Type: protocol.TypeDone}
	m, ok := e.(protocol.Message)
	if !ok {
		return done, nil
	}
	var req Request
	if err := json.Unmarshal(m.Body, &req); err != nil {
		return nil, err
	}
	if r := k.answer(req); r != nil {
		body, err := json.Marshal(r)
		if err != nil {
			return nil, err
		}
		done.Send = []protocol.Send{{To: m.From, Body: body}}
	}
	return done, nil
}

func (k *kvNode) Kill() error  { return nil }
func (k *kvNode) Close() error { return nil }

// store answers like a correct key-value service.
func store() func(Request) *Reply {
	data := map[string]string{}
	return func(req Request) *Reply {
		if req.Op == OpPut {
			data[req.Key] = *req.Value
			return &Reply{Op: ReplyPutOK, Req: req.Req}
		}
		r := &Reply{Op: ReplyGetOK, Req: req.Req}
		if v, ok := data[req.Key]; ok {
			r.Value = &v
		}
		return r
	}
}

type setup struct {
	seed    uint64
	clients int
	ops     int
	route   lockstep.Router // nil: Fixed(100)
	answer  func(Request) *Reply
	limit   vtime.Time
	trace   *trace.Writer // nil: no trace
}

// run drives the workload through the real loop, lockstep driver, and capitulum, and returns it with its history file.
func run(t *testing.T, su setup) (*Workload, string) {
	t.Helper()
	if su.route == nil {
		su.route = lockstep.Fixed(100)
	}
	if su.answer == nil {
		su.answer = store()
	}
	if su.limit == 0 {
		su.limit = 60_000_000
	}
	seeds := seed.NewSource(su.seed)
	node := &kvNode{answer: su.answer}
	launch := func(string) (capitulum.Node, error) { return node, nil }
	c, err := capitulum.New([]string{"n1", "n2", "n3"}, launch, seeds)
	if err != nil {
		t.Fatal(err)
	}
	// The driver and the workload need each other: the driver hands client events to w, and w sends through d.
	var w *Workload
	d, err := lockstep.New(lockstep.Config{Capitulum: c, Route: su.route, Trace: su.trace, OnClient: func(s *sim.Sim, ev sim.Event) error {
		return w.Handle(s, ev)
	}})
	if err != nil {
		t.Fatal(err)
	}
	var hist bytes.Buffer
	w, err = New(Config{Clients: su.clients, Ops: su.ops, Nodes: c.Names(), Seeds: seeds, Send: d.Send, History: &hist})
	if err != nil {
		t.Fatal(err)
	}
	if err := c.AddClients(w.Names()...); err != nil {
		t.Fatal(err)
	}
	s := sim.New(su.limit)
	for _, n := range c.Names() {
		if err := s.Schedule(sim.NewStart(0, n)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Start(s); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Run(d.Handle); err != nil {
		t.Fatal(err)
	}
	if err := w.Finish(su.limit); err != nil {
		t.Fatal(err)
	}
	return w, hist.String()
}

func TestFaultFreeRunIsAllOK(t *testing.T) {
	w, hist := run(t, setup{seed: 1, clients: 3, ops: 30})
	got := w.Entries()
	if len(got) != 30 {
		t.Fatalf("%d entries, want 30 (ops is the total for the run)", len(got))
	}
	if lines := strings.Count(hist, "\n"); lines != 30 {
		t.Fatalf("history has %d lines, want 30", lines)
	}
	written := map[string]string{} // value -> key
	nextReq := map[string]uint64{}
	puts, gets := 0, 0
	for _, e := range got {
		if e.Outcome != OK {
			t.Fatalf("not ok in a fault-free run: %+v", e)
		}
		if nextReq[e.Client]++; e.Req != nextReq[e.Client] {
			t.Fatalf("client %s req %d, want %d", e.Client, e.Req, nextReq[e.Client])
		}
		if e.End <= e.Start {
			t.Fatalf("end not after start: %+v", e)
		}
		if e.Op == OpPut {
			puts++
			written[*e.Value] = e.Key
			continue
		}
		gets++
		if e.Value != nil && written[*e.Value] != e.Key {
			t.Fatalf("get read %q, which no earlier put wrote to %s", *e.Value, e.Key)
		}
	}
	if puts == 0 || gets == 0 {
		t.Fatalf("want both puts and gets, got %d puts and %d gets", puts, gets)
	}
}

func TestLostRequestsAreUnknown(t *testing.T) {
	drop := func(vtime.Time, string, protocol.Send) ([]sim.Event, []trace.Line) { return nil, nil }
	w, _ := run(t, setup{seed: 1, clients: 3, ops: 9, route: drop})
	got := w.Entries()
	if len(got) != 9 {
		t.Fatalf("%d entries, want 9", len(got))
	}
	for _, e := range got {
		if e.Outcome != Unknown || e.End-e.Start != DefaultTimeout {
			t.Fatalf("want unknown after the timeout: %+v", e)
		}
		if e.Op == OpGet && e.Value != nil {
			t.Fatalf("an unknown get has no value: %+v", e)
		}
		if e.Op == OpPut && e.Value == nil {
			t.Fatalf("an unknown put keeps the value it tried to write: %+v", e)
		}
	}
}

// TestClientFaultsAreTraced: a fault rule that drops a client's request writes a trace line, like any other drop.
func TestClientFaultsAreTraced(t *testing.T) {
	net, err := network.New(seed.NewSource(1), network.Span{}, []network.Rule{{Fault: trace.KindDrop, From: []string{"c1"}, Chance: 1}})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	w, _ := run(t, setup{seed: 1, clients: 1, ops: 3, route: net.Route, trace: trace.New(&buf)})
	if got := strings.Count(buf.String(), `"kind":"drop"`); got != 3 {
		t.Fatalf("%d drop lines, want one per request:\n%s", got, buf.String())
	}
	for _, e := range w.Entries() {
		if e.Outcome != Unknown {
			t.Fatalf("a dropped request ends unknown: %+v", e)
		}
	}
}

func TestErrorReplyIsFail(t *testing.T) {
	refuse := func(req Request) *Reply { return &Reply{Op: ReplyError, Req: req.Req, Reason: "not primary"} }
	w, _ := run(t, setup{seed: 1, clients: 2, ops: 6, answer: refuse})
	for _, e := range w.Entries() {
		if e.Outcome != Fail {
			t.Fatalf("want fail: %+v", e)
		}
	}
}

// TestLateAndDuplicateRepliesAreIgnored: a reply after the timeout, or a second copy, adds no entry.
func TestLateAndDuplicateRepliesAreIgnored(t *testing.T) {
	slow := lockstep.Fixed(DefaultTimeout/2 + 1) // there and back takes longer than the timeout
	w, _ := run(t, setup{seed: 1, clients: 2, ops: 6, route: slow})
	got := w.Entries()
	if len(got) != 6 {
		t.Fatalf("late replies: %d entries, want 6", len(got))
	}
	for _, e := range got {
		if e.Outcome != Unknown {
			t.Fatalf("late reply: want unknown: %+v", e)
		}
	}

	twice := func(now vtime.Time, from string, s protocol.Send) ([]sim.Event, []trace.Line) {
		ev := sim.NewMessage(now+100, s.To, from, string(s.Body))
		return []sim.Event{ev, ev}, nil
	}
	w, _ = run(t, setup{seed: 1, clients: 2, ops: 6, route: twice})
	got = w.Entries()
	if len(got) != 6 {
		t.Fatalf("duplicates: %d entries, want 6", len(got))
	}
	for _, e := range got {
		if e.Outcome != OK {
			t.Fatalf("duplicates: want ok: %+v", e)
		}
	}
}

func TestFinishRecordsRequestsStillWaiting(t *testing.T) {
	silent := func(Request) *Reply { return nil }
	const end = 500_000 // before the first timeout
	w, hist := run(t, setup{seed: 1, clients: 3, ops: 100, answer: silent, limit: end})
	got := w.Entries()
	if len(got) != 3 {
		t.Fatalf("%d entries, want one per client", len(got))
	}
	for i, e := range got {
		if want := []string{"c1", "c2", "c3"}[i]; e.Client != want {
			t.Fatalf("entry %d is %s, want %s: Finish goes in client order", i, e.Client, want)
		}
		if e.Outcome != Unknown || e.End != end {
			t.Fatalf("want unknown ending at the run's end: %+v", e)
		}
	}
	if strings.Count(hist, "\n") != 3 {
		t.Fatalf("history file:\n%s", hist)
	}
}

func TestSameSeedSameHistory(t *testing.T) {
	_, a := run(t, setup{seed: 7, clients: 3, ops: 40})
	_, b := run(t, setup{seed: 7, clients: 3, ops: 40})
	if a != b {
		t.Fatal("the same seed gave two different histories")
	}
	_, c := run(t, setup{seed: 8, clients: 3, ops: 40})
	if a == c {
		t.Fatal("seeds 7 and 8 gave the same history")
	}
}

// direct delivers a message one microsecond later, with no network.
func direct(s *sim.Sim, from string, m protocol.Send) error {
	return s.Schedule(sim.NewMessage(s.Now()+1, m.To, from, string(m.Body)))
}

func TestWrongReplyStopsRun(t *testing.T) {
	wrong := func(req Request) *Reply { return &Reply{Op: "put_ok", Req: req.Req} }
	seeds := seed.NewSource(3)
	w, err := New(Config{Clients: 1, Ops: 5, Nodes: []string{"n1"}, Seeds: seeds, Send: direct})
	if err != nil {
		t.Fatal(err)
	}
	// n1 answers everything with put_ok: puts finish, and the first get must stop the run.
	s := sim.New(10_000_000)
	if err := w.Start(s); err != nil {
		t.Fatal(err)
	}
	_, runErr := s.Run(func(s *sim.Sim, ev sim.Event) error {
		if ev.Kind != sim.EventMessage || ev.Node != "n1" {
			return w.Handle(s, ev)
		}
		var req Request
		if err := json.Unmarshal([]byte(ev.Message.Body), &req); err != nil {
			return err
		}
		body, _ := json.Marshal(wrong(req))
		return s.Schedule(sim.NewMessage(s.Now()+1, "c1", "n1", string(body)))
	})
	if runErr == nil || !strings.Contains(runErr.Error(), `answered c1's get request`) {
		t.Fatalf("want an error for put_ok answering a get, got %v", runErr)
	}
}

func TestNewChecksConfig(t *testing.T) {
	ok := Config{Clients: 1, Ops: 1, Nodes: []string{"n1"}, Seeds: seed.NewSource(1), Send: direct}
	bad := map[string]func(*Config){
		"no clients":       func(c *Config) { c.Clients = 0 },
		"no ops":           func(c *Config) { c.Ops = 0 },
		"no nodes":         func(c *Config) { c.Nodes = nil },
		"no seeds":         func(c *Config) { c.Seeds = nil },
		"no send":          func(c *Config) { c.Send = nil },
		"negative timeout": func(c *Config) { c.Timeout = -1 },
	}
	for name, change := range bad {
		cfg := ok
		change(&cfg)
		if _, err := New(cfg); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
	w, err := New(ok)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(w.Names(), []string{"c1"}) {
		t.Fatalf("names %v", w.Names())
	}
}
