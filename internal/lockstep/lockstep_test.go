package lockstep

import (
	"crypto/sha256"
	"errors"
	"fmt"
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

// logLine is one log line a floret put in a reply.
type logLine struct {
	Time sim.Time
	Node string
	Line string
}

// runRing runs three real ring florets with master seed 4217 and returns every log line and the result.
func runRing(t *testing.T) ([]logLine, sim.Result) {
	t.Helper()
	return runCluster(t, []string{"n1", "n2", "n3"}, func(string) []string { return []string{ringBin} })
}

// runCluster runs real florets, each started with the command it is given, and returns every log line and the result.
func runCluster(t *testing.T, names []string, command func(name string) []string) ([]logLine, sim.Result) {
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
	d, err := New(Config{
		Capitulum: c,
		Route:     Fixed(100),
		OnLog:     func(now sim.Time, node, line string) { logs = append(logs, logLine{now, node, line}) },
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
	return logs, res
}

// TestRingThreeFlorets is the build guide's first CP9 test: three test florets pass a message around a ring.
func TestRingThreeFlorets(t *testing.T) {
	logs, res := runRing(t)
	if len(logs) != 9 {
		t.Fatalf("want 9 hops, got %d: %+v", len(logs), logs)
	}
	// n1 starts at time 1, so hop k arrives at 1 + 100k, at n2, n3, n1, n2, ...
	order := []string{"n2", "n3", "n1"}
	for i, l := range logs {
		hop := i + 1
		want := logLine{sim.Time(1 + 100*hop), order[i%3], fmt.Sprintf("hop=%d", hop)}
		if l != want {
			t.Fatalf("hop %d = %+v, want %+v", hop, l, want)
		}
	}
	if res.Reason != sim.StopQueueEmpty || res.Time != 901 {
		t.Fatalf("result = %+v, want queue empty at 901", res)
	}
}

// TestTwentyRunsSameHash stands in for the build guide's second CP9 test until the CP5 trace exists:
// twenty runs of one seed hash their log lines to the same value.
func TestTwentyRunsSameHash(t *testing.T) {
	hash := func() [32]byte {
		logs, res := runRing(t)
		return sha256.Sum256([]byte(fmt.Sprintf("%v|%+v", logs, res)))
	}
	first := hash()
	for i := 1; i < 20; i++ {
		if got := hash(); got != first {
			t.Fatalf("run %d hashed differently", i+1)
		}
	}
}

// fakeNode is an in-memory floret whose replies the test scripts.
type fakeNode struct {
	reply func(event any) *protocol.Done
	fail  error
}

func (f *fakeNode) SendInit(protocol.Init) (*protocol.Done, error) {
	v := protocol.Version
	return &protocol.Done{Type: protocol.TypeDone, Protocol: &v}, nil
}

func (f *fakeNode) Send(e any) (*protocol.Done, error) {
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

// schedule adds events to the run or fails the test.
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
	n1.reply = func(any) *protocol.Done {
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
	n1 := &fakeNode{reply: func(any) *protocol.Done {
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

// TestNewNeedsCapitulum: a driver without a capitulum is refused.
func TestNewNeedsCapitulum(t *testing.T) {
	if _, err := New(Config{}); err == nil {
		t.Fatal("New without a capitulum should fail")
	}
}
