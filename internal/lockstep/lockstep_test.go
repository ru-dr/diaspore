package lockstep

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"

	"github.com/ru-dr/diaspore/internal/capitulum"
	"github.com/ru-dr/diaspore/internal/floret"
	"github.com/ru-dr/diaspore/internal/protocol"
	"github.com/ru-dr/diaspore/internal/seed"
	"github.com/ru-dr/diaspore/internal/sim"
	"github.com/ru-dr/diaspore/internal/trace"
	"github.com/ru-dr/diaspore/internal/vtime"
)

// ringBin is the raw ring floret built once in TestMain.
var ringBin string

// TestMain builds the ring test floret.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "diaspore-lockstep")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	ringBin = filepath.Join(dir, "ring")
	if runtime.GOOS == "windows" {
		ringBin += ".exe"
	}
	build := exec.Command("go", "build", "-o", ringBin, filepath.Join("..", "..", "testdata", "ring"))
	if msg, err := build.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "building ring: %v\n%s", err, msg)
		os.Exit(1)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

type logLine struct {
	Time vtime.Time
	Node string
	Line string
}

// runRing runs three real ring florets with master seed 4217 and returns every log line, the result, and the trace hash.
func runRing(t *testing.T) ([]logLine, sim.Result, string) {
	t.Helper()
	return runCluster(t, []string{"n1", "n2", "n3"}, func(string) []string { return []string{ringBin} })
}

// runCluster runs real florets, each started with the command it is given, and returns every log line,
// the result, and the trace hash.
func runCluster(t *testing.T, names []string, command func(name string) []string) ([]logLine, sim.Result, string) {
	t.Helper()
	launch := func(name string) (capitulum.Node, error) {
		return floret.Start(floret.Config{Name: name, Command: command(name)})
	}
	c, err := capitulum.New(names, launch, seed.NewSource(4217))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	var logs []logLine
	tw := trace.New(io.Discard)
	d, err := New(Config{
		Capitulum: c,
		Route:     Fixed(100),
		OnLog:     func(now vtime.Time, node, line string) { logs = append(logs, logLine{now, node, line}) },
		Trace:     tw,
	})
	if err != nil {
		t.Fatal(err)
	}
	s := sim.New(1_000_000)
	for _, n := range c.Names() {
		if err := s.Schedule(sim.NewStart(0, n)); err != nil {
			t.Fatal(err)
		}
	}
	res, err := s.Run(d.Handle)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	return logs, res, tw.Sum()
}

// TestRingThreeFlorets is the build guide's first CP9 test: three test florets pass a message around a ring.
func TestRingThreeFlorets(t *testing.T) {
	logs, res, _ := runRing(t)
	if len(logs) != 9 {
		t.Fatalf("want 9 hops, got %d: %+v", len(logs), logs)
	}
	// n1 starts at time 1, so hop k arrives at 1 + 100k, at n2, n3, n1, n2, ...
	order := []string{"n2", "n3", "n1"}
	for i, l := range logs {
		hop := i + 1
		want := logLine{vtime.Time(1 + 100*hop), order[i%3], fmt.Sprintf("hop=%d", hop)}
		if l != want {
			t.Fatalf("hop %d = %+v, want %+v", hop, l, want)
		}
	}
	if res.Reason != sim.StopQueueEmpty || res.Time != 901 {
		t.Fatalf("result = %+v, want queue empty at 901", res)
	}
}

// TestTwentyRunsSameHash is the build guide's second CP9 test: twenty runs of one seed give one trace hash.
func TestTwentyRunsSameHash(t *testing.T) {
	_, _, first := runRing(t)
	for i := 1; i < 20; i++ {
		if _, _, got := runRing(t); got != first {
			t.Fatalf("run %d hashed to %s, run 1 to %s", i+1, got, first)
		}
	}
}

// fakeNode is an in-memory floret whose replies the test scripts.
type fakeNode struct {
	reply func(event protocol.Event) *protocol.Done
	fail  error
}

func (f *fakeNode) SendInit(protocol.Init) (*protocol.Done, error) {
	v := protocol.Version
	return &protocol.Done{Type: protocol.TypeDone, Protocol: &v}, nil
}

func (f *fakeNode) Send(e protocol.Event) (*protocol.Done, error) {
	if f.fail != nil {
		return nil, f.fail
	}
	if f.reply != nil {
		if d := f.reply(e); d != nil {
			return d, nil
		}
	}
	return &protocol.Done{Type: protocol.TypeDone}, nil
}

func (f *fakeNode) Kill() error {
	return nil
}

func (f *fakeNode) Close() error {
	return nil
}

// fakeRun builds a driver over fake nodes n1 and n2, where n1 uses the given node.
func fakeRun(t *testing.T, n1 *fakeNode, cfg Config) (*Driver, *sim.Sim) {
	t.Helper()
	launch := func(name string) (capitulum.Node, error) {
		if name == "n1" {
			return n1, nil
		}
		return &fakeNode{}, nil
	}
	c, err := capitulum.New([]string{"n1", "n2"}, launch, seed.NewSource(1))
	if err != nil {
		t.Fatal(err)
	}
	cfg.Capitulum = c
	d, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return d, sim.New(1_000_000)
}

func schedule(t *testing.T, s *sim.Sim, evs ...sim.Event) {
	t.Helper()
	for _, ev := range evs {
		if err := s.Schedule(ev); err != nil {
			t.Fatal(err)
		}
	}
}

// TestMessageToDownNodeIsDropped: ADR 0010, a message to a crashed node is lost and the run goes on.
func TestMessageToDownNodeIsDropped(t *testing.T) {
	d, s := fakeRun(t, &fakeNode{}, Config{})
	schedule(t, s, sim.NewStart(0, "n1"), sim.NewStart(0, "n2"), sim.NewCrash(10, "n2"), sim.NewMessage(20, "n2", "n1", `{}`))
	if _, err := s.Run(d.Handle); err != nil {
		t.Fatal(err)
	}
	if d.Stats.Dropped != 1 || d.Stats.Messages != 0 || d.Stats.Crashes != 1 {
		t.Fatalf("unexpected stats: %+v", d.Stats)
	}
}

// TestCrashWipesTimer: a timer set before a crash is skipped when its event pops.
func TestCrashWipesTimer(t *testing.T) {
	n1 := &fakeNode{}
	d, s := fakeRun(t, n1, Config{})
	// n1's reply to a message sets a timer for 100 later; then n1 crashes before it fires.
	n1.reply = func(protocol.Event) *protocol.Done {
		return &protocol.Done{Type: protocol.TypeDone, SetTimers: []protocol.SetTimer{{ID: "election", After: 100}}}
	}
	schedule(t, s, sim.NewStart(0, "n1"), sim.NewMessage(5, "n1", "n2", `{}`), sim.NewCrash(50, "n1"))
	if _, err := s.Run(d.Handle); err != nil {
		t.Fatal(err)
	}
	if d.Stats.TimersSkipped != 1 || d.Stats.Timers != 0 {
		t.Fatalf("the wiped timer should be skipped: %+v", d.Stats)
	}
}

// TestClientMessagesGoToOnClient: a send to a registered client reaches the workload hook, not a floret.
func TestClientMessagesGoToOnClient(t *testing.T) {
	n1 := &fakeNode{reply: func(protocol.Event) *protocol.Done {
		return &protocol.Done{Type: protocol.TypeDone, Send: []protocol.Send{{To: "c1", Body: []byte(`{"op":"put_ok"}`)}}}
	}}
	var got []sim.Event
	d, s := fakeRun(t, n1, Config{OnClient: func(s *sim.Sim, ev sim.Event) error {
		got = append(got, ev)
		return nil
	}})
	if err := d.cfg.Capitulum.AddClients("c1"); err != nil {
		t.Fatal(err)
	}
	schedule(t, s, sim.NewStart(0, "n1"), sim.NewMessage(5, "n1", "c1", `{"op":"put"}`))
	if _, err := s.Run(d.Handle); err != nil {
		t.Fatal(err)
	}
	want := []sim.Event{sim.NewMessage(5, "c1", "n1", `{"op":"put_ok"}`)}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("client got %+v, want %+v", got, want)
	}
}

// TestClientTimeoutGoesToOnClient: a client timeout reaches the workload hook and no floret.
func TestClientTimeoutGoesToOnClient(t *testing.T) {
	var got []sim.Event
	d, s := fakeRun(t, &fakeNode{}, Config{OnClient: func(s *sim.Sim, ev sim.Event) error {
		got = append(got, ev)
		return nil
	}})
	schedule(t, s, sim.NewClientTimeout(7, "c1", 3))
	if _, err := s.Run(d.Handle); err != nil {
		t.Fatal(err)
	}
	want := []sim.Event{sim.NewClientTimeout(7, "c1", 3)}
	if !reflect.DeepEqual(got, want) || d.Stats.ClientEvents != 1 {
		t.Fatalf("client got %+v (stats %+v), want %+v", got, d.Stats, want)
	}
}

// TestFloretErrorStopsRun: a floret that breaks the protocol stops the run with its error.
func TestFloretErrorStopsRun(t *testing.T) {
	broken := errors.New("floret n1: invalid reply")
	d, s := fakeRun(t, &fakeNode{fail: broken}, Config{})
	schedule(t, s, sim.NewStart(0, "n1"), sim.NewMessage(5, "n1", "n2", `{}`))
	res, err := s.Run(d.Handle)
	if !errors.Is(err, broken) || res.Reason != sim.StopError {
		t.Fatalf("want the floret error and StopError, got %v, %+v", err, res)
	}
}

// TestUnknownKindStopsRun: an event the driver does not know is an error, not silently skipped.
func TestUnknownKindStopsRun(t *testing.T) {
	d, s := fakeRun(t, &fakeNode{}, Config{})
	if err := d.Handle(s, sim.Event{Time: 0, Kind: sim.EventKind(99), Node: "n1"}); err == nil {
		t.Fatal("an unknown kind should be an error")
	}
}

func TestNewNeedsCapitulum(t *testing.T) {
	if _, err := New(Config{}); err == nil {
		t.Fatal("New without a capitulum should fail")
	}
}

func traceLines(t *testing.T, data []byte) []trace.Line {
	t.Helper()
	var out []trace.Line
	for _, raw := range bytes.Split(bytes.TrimSuffix(data, []byte("\n")), []byte("\n")) {
		var l trace.Line
		if err := json.Unmarshal(raw, &l); err != nil {
			t.Fatalf("trace line does not parse: %v\n%s", err, raw)
		}
		out = append(out, l)
	}
	return out
}

// TestCrashAndRestartInTrace is the build guide's last CP11 check: a crash and the restart after it show up in the trace.
// A message to a down node is a lost line; a skipped timer leaves no line, since nothing was sent.
func TestCrashAndRestartInTrace(t *testing.T) {
	var buf bytes.Buffer
	n1 := &fakeNode{reply: func(protocol.Event) *protocol.Done {
		return &protocol.Done{Type: protocol.TypeDone, SetTimers: []protocol.SetTimer{{ID: "t", After: 100}}}
	}}
	d, s := fakeRun(t, n1, Config{Trace: trace.New(&buf)})
	schedule(t, s,
		sim.NewStart(0, "n1"),
		sim.NewMessage(5, "n1", "n2", `{}`),  // n1 sets timer t for 105
		sim.NewCrash(50, "n1"),               // wipes the timer
		sim.NewMessage(60, "n1", "n2", `{}`), // dropped: n1 is down
		sim.NewStart(70, "n1"),
	)
	if _, err := s.Run(d.Handle); err != nil {
		t.Fatal(err)
	}

	type want struct {
		kind  string
		step  int
		time  vtime.Time
		event string
	}
	wants := []want{
		{trace.KindStep, 1, 0, protocol.TypeInit},
		{trace.KindStep, 2, 5, protocol.TypeMessage},
		{trace.KindCrash, 3, 50, ""},
		{trace.KindLost, 4, 60, ""},
		{trace.KindStep, 5, 70, protocol.TypeInit},
	}
	lines := traceLines(t, buf.Bytes())
	if len(lines) != len(wants) {
		t.Fatalf("want %d lines, got %d:\n%s", len(wants), len(lines), buf.Bytes())
	}
	for i, w := range wants {
		l := lines[i]
		var head struct{ Type string }
		if l.Event != nil {
			raw, _ := json.Marshal(l.Event)
			json.Unmarshal(raw, &head)
		}
		if l.Kind != w.kind || l.Step != w.step || l.Time != w.time || l.Node != "n1" || head.Type != w.event {
			t.Errorf("line %d = %s %d %d %s %q, want %+v", i+1, l.Kind, l.Step, l.Time, l.Node, head.Type, w)
		}
		if (l.Reply == nil) != (w.kind != trace.KindStep) {
			t.Errorf("line %d: reply = %v, want one only on step lines", i+1, l.Reply)
		}
	}
	if d.Stats.TimersSkipped != 1 || d.Stats.Dropped != 1 {
		t.Fatalf("unexpected stats: %+v", d.Stats)
	}
}
