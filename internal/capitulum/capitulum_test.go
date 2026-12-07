package capitulum

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"strings"
	"testing"

	"github.com/ru-dr/diaspore/internal/floret"
	"github.com/ru-dr/diaspore/internal/protocol"
	"github.com/ru-dr/diaspore/internal/seed"
	"github.com/ru-dr/diaspore/internal/vtime"
)

// The CP8 process driver must satisfy Node without any adapter (ADR 0012).
var _ Node = (*floret.Process)(nil)

// bin holds the raw test florets built once in TestMain.
var bin = map[string]string{}

// TestMain builds the echo and counter test florets for the real-process tests.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "diaspore-capitulum")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	for _, name := range []string{"echo", "counter"} {
		out := filepath.Join(dir, name)
		if runtime.GOOS == "windows" {
			out += ".exe"
		}
		build := exec.Command("go", "build", "-o", out, filepath.Join("..", "..", "testdata", name))
		if msg, err := build.CombinedOutput(); err != nil {
			fmt.Fprintf(os.Stderr, "building %s: %v\n%s", name, err, msg)
			os.Exit(1)
		}
		bin[name] = out
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// replyFunc decides a fake node's reply to one event; nil means an empty done.
type replyFunc func(event any) *protocol.Done

// fakeNode is an in-memory floret that records what the capitulum sends it.
type fakeNode struct {
	reply  replyFunc
	inits  []protocol.Init
	sent   []any
	killed bool
	closed bool
}

func (f *fakeNode) SendInit(i protocol.Init) (*protocol.Done, error) {
	f.inits = append(f.inits, i)
	d := f.answer(i)
	v := protocol.Version
	d.Protocol = &v
	return d, nil
}

func (f *fakeNode) Send(e any) (*protocol.Done, error) {
	f.sent = append(f.sent, e)
	return f.answer(e), nil
}

// answer returns the scripted reply, or an empty done.
func (f *fakeNode) answer(e any) *protocol.Done {
	if f.reply != nil {
		if d := f.reply(e); d != nil {
			return d
		}
	}
	return &protocol.Done{Type: protocol.TypeDone}
}

func (f *fakeNode) Kill() error {
	f.killed = true
	return nil
}

func (f *fakeNode) Close() error {
	f.closed = true
	return nil
}

// fakes launches fake nodes, gives each its scripted behavior, and remembers them in launch order.
type fakes struct {
	behave  map[string]replyFunc
	started []*fakeNode
}

func (l *fakes) launch(name string) (Node, error) {
	n := &fakeNode{reply: l.behave[name]}
	l.started = append(l.started, n)
	return n, nil
}

// newFake builds a capitulum of n1, n2, n3 on fake nodes with master seed 4217.
func newFake(t *testing.T, behave map[string]replyFunc) (*Capitulum, *fakes) {
	t.Helper()
	l := &fakes{behave: behave}
	c, err := New([]string{"n1", "n2", "n3"}, l.launch, seed.NewSource(4217))
	if err != nil {
		t.Fatal(err)
	}
	return c, l
}

// str returns a pointer to s, for store values.
func str(s string) *string { return &s }

// setTimer is a reply that sets one timer.
func setTimer(id string, after vtime.Time) *protocol.Done {
	return &protocol.Done{Type: protocol.TypeDone, SetTimers: []protocol.SetTimer{{ID: id, After: after}}}
}

// ---- CP9: starting, sending, crashing ----

// TestInitHasPeersInFixedOrder: peers are the other nodes in config order, never the node itself.
func TestInitHasPeersInFixedOrder(t *testing.T) {
	c, l := newFake(t, nil)
	if _, err := c.Start("n2", 0); err != nil {
		t.Fatal(err)
	}
	init := l.started[0].inits[0]
	if init.Node != "n2" || init.Protocol != protocol.Version || init.Time != 0 {
		t.Fatalf("unexpected init: %+v", init)
	}
	if want := []string{"n1", "n3"}; !reflect.DeepEqual(init.Peers, want) {
		t.Fatalf("peers = %v, want %v", init.Peers, want)
	}
	if init.Stored == nil {
		t.Fatal("stored must be {} on a first start, not nil")
	}
}

// TestRandSeedIsDeterministicAndMasked: same master seed, same node seeds; all fit in 2^53 - 1.
func TestRandSeedIsDeterministicAndMasked(t *testing.T) {
	seeds := func() []int64 {
		c, l := newFake(t, nil)
		for _, n := range c.Names() {
			if _, err := c.Start(n, 0); err != nil {
				t.Fatal(err)
			}
		}
		var out []int64
		for _, f := range l.started {
			out = append(out, f.inits[0].RandSeed)
		}
		return out
	}
	first, second := seeds(), seeds()
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("same master seed gave different node seeds: %v vs %v", first, second)
	}
	for _, s := range first {
		if s < 0 || s > protocol.MaxInt {
			t.Fatalf("rand_seed %d is outside 0 to 2^53 - 1", s)
		}
	}
	if first[0] == first[1] || first[1] == first[2] {
		t.Fatalf("different nodes should get different seeds: %v", first)
	}
}

// TestRestartGetsFreshNodeAndNewSeed: a restart launches a new node with the restart time and a new seed.
func TestRestartGetsFreshNodeAndNewSeed(t *testing.T) {
	c, l := newFake(t, nil)
	if _, err := c.Start("n1", 0); err != nil {
		t.Fatal(err)
	}
	if err := c.Crash("n1"); err != nil {
		t.Fatal(err)
	}
	if !l.started[0].killed || c.Up("n1") {
		t.Fatal("crash should kill the node and mark it down")
	}
	if _, err := c.Start("n1", 1900000); err != nil {
		t.Fatal(err)
	}
	if len(l.started) != 2 {
		t.Fatalf("restart should launch a fresh node, launched %d", len(l.started))
	}
	before, after := l.started[0].inits[0], l.started[1].inits[0]
	if after.Time != 1900000 {
		t.Fatalf("restart init time = %d, want 1900000", after.Time)
	}
	if before.RandSeed == after.RandSeed {
		t.Fatal("a restart should draw a new rand_seed")
	}
}

// TestSendToDownNode: a node that is not running gets no events, before start or after a crash.
func TestSendToDownNode(t *testing.T) {
	c, _ := newFake(t, nil)
	if _, err := c.Send("n2", 10, protocol.NewTimer(10, "election")); !errors.Is(err, ErrDown) {
		t.Fatalf("want ErrDown before start, got %v", err)
	}
	if _, err := c.Start("n2", 0); err != nil {
		t.Fatal(err)
	}
	if err := c.Crash("n2"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Send("n2", 20, protocol.NewTimer(20, "election")); !errors.Is(err, ErrDown) {
		t.Fatalf("want ErrDown after crash, got %v", err)
	}
}

// TestUnknownAndDuplicateNames: names must be known, unique and not empty.
func TestUnknownAndDuplicateNames(t *testing.T) {
	c, _ := newFake(t, nil)
	if _, err := c.Start("n9", 0); err == nil {
		t.Fatal("starting an unknown node should fail")
	}
	l := &fakes{}
	if _, err := New([]string{"n1", "n1"}, l.launch, seed.NewSource(1)); err == nil {
		t.Fatal("duplicate names should be refused")
	}
	if _, err := New([]string{"n1", ""}, l.launch, seed.NewSource(1)); err == nil {
		t.Fatal("an empty name should be refused")
	}
}

// TestStartTwiceRefused: a running node cannot be started again without a crash first.
func TestStartTwiceRefused(t *testing.T) {
	c, _ := newFake(t, nil)
	if _, err := c.Start("n1", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Start("n1", 5); err == nil {
		t.Fatal("starting a running node should fail")
	}
}

// TestCloseStopsEveryNode: Close stops all running nodes.
func TestCloseStopsEveryNode(t *testing.T) {
	c, l := newFake(t, nil)
	for _, n := range c.Names() {
		if _, err := c.Start(n, 0); err != nil {
			t.Fatal(err)
		}
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	for i, f := range l.started {
		if !f.closed {
			t.Fatalf("node %d was not closed", i)
		}
	}
	if c.Up("n1") {
		t.Fatal("nodes should be down after Close")
	}
}

// TestSendTargetsChecked: no sends to yourself or to unknown names; registered clients are fine.
func TestSendTargetsChecked(t *testing.T) {
	sendTo := func(to string) replyFunc {
		return func(e any) *protocol.Done {
			if _, ok := e.(protocol.Message); ok {
				return &protocol.Done{Type: protocol.TypeDone, Send: []protocol.Send{{To: to, Body: json.RawMessage(`{}`)}}}
			}
			return nil
		}
	}
	msg := protocol.NewMessage(5, "n2", json.RawMessage(`{}`))
	cases := []struct {
		to, want string
	}{
		{"n1", "send to itself"},
		{"n9", "send to unknown name"},
		{"c1", ""},
	}
	for _, tc := range cases {
		c, _ := newFake(t, map[string]replyFunc{"n1": sendTo(tc.to)})
		if err := c.AddClients("c1"); err != nil {
			t.Fatal(err)
		}
		if _, err := c.Start("n1", 0); err != nil {
			t.Fatal(err)
		}
		_, err := c.Send("n1", 5, msg)
		if tc.want == "" && err != nil {
			t.Fatalf("send to %s: %v", tc.to, err)
		}
		if tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
			t.Fatalf("send to %s: want error %q, got %v", tc.to, tc.want, err)
		}
	}
	c, _ := newFake(t, nil)
	if err := c.AddClients("n1"); err == nil {
		t.Fatal("a client may not share a node's name")
	}
}

// ---- CP10: timers ----

// TestTimerFiresAtNowPlusAfter: a timer set at time t with delay d is scheduled for t + d.
func TestTimerFiresAtNowPlusAfter(t *testing.T) {
	c, _ := newFake(t, map[string]replyFunc{"n1": func(any) *protocol.Done { return setTimer("election", 300000) }})
	eff, err := c.Start("n1", 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(eff.Timers) != 1 {
		t.Fatalf("want one timer, got %+v", eff.Timers)
	}
	got := eff.Timers[0]
	if got.Node != "n1" || got.ID != "election" || got.At != 300050 || got.Gen == 0 {
		t.Fatalf("unexpected timer: %+v", got)
	}
	_, fired, err := c.FireTimer("n1", "election", got.Gen, got.At)
	if err != nil || !fired {
		t.Fatalf("a live timer should fire: fired=%v err=%v", fired, err)
	}
	if c.PendingTimers("n1") != 1 {
		t.Fatal("the reply to the timer set it again, so one should be pending")
	}
}

// TestCancelStopsTimer: a cancelled timer is skipped when its event pops.
func TestCancelStopsTimer(t *testing.T) {
	reply := func(e any) *protocol.Done {
		if _, ok := e.(protocol.Message); ok {
			return &protocol.Done{Type: protocol.TypeDone, CancelTimers: []string{"election"}}
		}
		return setTimer("election", 300000)
	}
	c, _ := newFake(t, map[string]replyFunc{"n1": reply})
	eff, err := c.Start("n1", 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Send("n1", 1000, protocol.NewMessage(1000, "n2", json.RawMessage(`{}`))); err != nil {
		t.Fatal(err)
	}
	_, fired, err := c.FireTimer("n1", "election", eff.Timers[0].Gen, eff.Timers[0].At)
	if err != nil || fired {
		t.Fatalf("a cancelled timer must not fire: fired=%v err=%v", fired, err)
	}
}

// TestSettingAgainMovesTimer: setting the same id again replaces it, so only the newer one fires.
func TestSettingAgainMovesTimer(t *testing.T) {
	c, _ := newFake(t, map[string]replyFunc{"n1": func(any) *protocol.Done { return setTimer("election", 300000) }})
	first, err := c.Start("n1", 0)
	if err != nil {
		t.Fatal(err)
	}
	second, err := c.Send("n1", 1000, protocol.NewMessage(1000, "n2", json.RawMessage(`{}`)))
	if err != nil {
		t.Fatal(err)
	}
	old, moved := first.Timers[0], second.Timers[0]
	if moved.At != 301000 || moved.Gen <= old.Gen {
		t.Fatalf("timer did not move: old %+v, new %+v", old, moved)
	}
	if _, fired, _ := c.FireTimer("n1", "election", old.Gen, old.At); fired {
		t.Fatal("the replaced timer must not fire")
	}
	if _, fired, _ := c.FireTimer("n1", "election", moved.Gen, moved.At); !fired {
		t.Fatal("the new timer should fire")
	}
}

// TestCancelThenSetInOneReply: within one reply, cancel runs before set, so the timer stays set.
func TestCancelThenSetInOneReply(t *testing.T) {
	reply := func(any) *protocol.Done {
		d := setTimer("election", 500)
		d.CancelTimers = []string{"election", "never-set"}
		return d
	}
	c, _ := newFake(t, map[string]replyFunc{"n1": reply})
	eff, err := c.Start("n1", 0)
	if err != nil {
		t.Fatalf("cancelling an unknown id must be ignored: %v", err)
	}
	if _, fired, _ := c.FireTimer("n1", "election", eff.Timers[0].Gen, 500); !fired {
		t.Fatal("cancel then set in one reply should leave the timer set")
	}
}

// TestCrashWipesTimers: timers set before a crash never fire after the restart (ADR 0010).
func TestCrashWipesTimers(t *testing.T) {
	c, _ := newFake(t, map[string]replyFunc{"n1": func(e any) *protocol.Done {
		if _, ok := e.(protocol.Init); ok {
			return setTimer("election", 300000)
		}
		return nil
	}})
	eff, err := c.Start("n1", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Crash("n1"); err != nil {
		t.Fatal(err)
	}
	if _, fired, _ := c.FireTimer("n1", "election", eff.Timers[0].Gen, 300000); fired {
		t.Fatal("a timer must not fire while its node is down")
	}
	if _, err := c.Start("n1", 100000); err != nil {
		t.Fatal(err)
	}
	if _, fired, _ := c.FireTimer("n1", "election", eff.Timers[0].Gen, 300000); fired {
		t.Fatal("a timer from before the crash must not fire after the restart")
	}
}

// runTimers stands in for the CP4 loop in tests: it fires the earliest timer until the next one is past end.
func runTimers(t *testing.T, c *Capitulum, pending []TimerSet, end vtime.Time) []protocol.Send {
	t.Helper()
	var sends []protocol.Send
	for len(pending) > 0 {
		sort.SliceStable(pending, func(i, j int) bool {
			if pending[i].At != pending[j].At {
				return pending[i].At < pending[j].At
			}
			return pending[i].Gen < pending[j].Gen
		})
		next := pending[0]
		pending = pending[1:]
		if next.At > end {
			break
		}
		eff, fired, err := c.FireTimer(next.Node, next.ID, next.Gen, next.At)
		if err != nil {
			t.Fatal(err)
		}
		if fired {
			sends = append(sends, eff.Sends...)
			pending = append(pending, eff.Timers...)
		}
	}
	return sends
}

// TestHeartbeat is the build guide's CP10 test: a 100 ms heartbeat run for 1 s sends 10 heartbeats.
// Predicted on paper: the timer fires at 100, 200, ..., 1000 ms, and each firing sends one heartbeat.
func TestHeartbeat(t *testing.T) {
	heartbeat := func(e any) *protocol.Done {
		d := setTimer("heartbeat", 100000)
		if _, ok := e.(protocol.Timer); ok {
			d.Send = []protocol.Send{{To: "n2", Body: json.RawMessage(`{"op":"heartbeat"}`)}}
		}
		return d
	}
	c, _ := newFake(t, map[string]replyFunc{"n1": heartbeat})
	if _, err := c.Start("n2", 0); err != nil {
		t.Fatal(err)
	}
	eff, err := c.Start("n1", 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(runTimers(t, c, eff.Timers, 1000000)); got != 10 {
		t.Fatalf("heartbeats in 1s = %d, want 10", got)
	}
}

// ---- CP11: storage, crash and restart ----

// TestStoreMergesAndDeletes: store sets listed keys, null deletes, and missing keys stay.
func TestStoreMergesAndDeletes(t *testing.T) {
	reply := func(e any) *protocol.Done {
		if _, ok := e.(protocol.Init); ok {
			return &protocol.Done{Type: protocol.TypeDone, Store: map[string]*string{"a": str("1"), "b": str("2")}}
		}
		return &protocol.Done{Type: protocol.TypeDone, Store: map[string]*string{"b": nil, "c": str("3")}}
	}
	c, l := newFake(t, map[string]replyFunc{"n1": reply})
	if _, err := c.Start("n1", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Send("n1", 10, protocol.NewMessage(10, "n2", json.RawMessage(`{}`))); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"a": "1", "c": "3"}
	if got := c.Stored("n1"); !reflect.DeepEqual(got, want) {
		t.Fatalf("stored = %v, want %v", got, want)
	}
	// The restart's init carries exactly that state, and changing it cannot reach the capitulum.
	if err := c.Crash("n1"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Start("n1", 500); err != nil {
		t.Fatal(err)
	}
	restarted := l.started[1].inits[0].Stored
	if !reflect.DeepEqual(restarted, want) {
		t.Fatalf("restart init stored = %v, want %v", restarted, want)
	}
	restarted["a"] = "changed"
	if c.Stored("n1")["a"] != "1" {
		t.Fatal("init.stored must be a copy")
	}
}

// TestCounterSurvivesCrash is the build guide's CP11 test with a real process:
// a counter floret crashes, restarts, and continues from its stored value.
func TestCounterSurvivesCrash(t *testing.T) {
	launch := func(name string) (Node, error) {
		return floret.Start(floret.Config{Name: name, Command: []string{bin["counter"]}})
	}
	c, err := New([]string{"n1"}, launch, seed.NewSource(4217))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	if err := c.AddClients("c1"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Start("n1", 0); err != nil {
		t.Fatal(err)
	}
	msg := func(at vtime.Time) protocol.Message {
		return protocol.NewMessage(at, "c1", json.RawMessage(`{"op":"incr"}`))
	}
	for i := vtime.Time(1); i <= 3; i++ {
		if _, err := c.Send("n1", i*1000, msg(i*1000)); err != nil {
			t.Fatal(err)
		}
	}
	if err := c.Crash("n1"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Start("n1", 10000); err != nil {
		t.Fatal(err)
	}
	eff, err := c.Send("n1", 11000, msg(11000))
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"count=4"}; !reflect.DeepEqual(eff.Logs, want) {
		t.Fatalf("after restart logs = %v, want %v", eff.Logs, want)
	}
	if got := c.Stored("n1")["count"]; got != "4" {
		t.Fatalf("stored count = %q, want 4", got)
	}
}

// TestRealFlorets drives three real echo processes through the capitulum.
func TestRealFlorets(t *testing.T) {
	launch := func(name string) (Node, error) {
		return floret.Start(floret.Config{Name: name, Command: []string{bin["echo"]}})
	}
	c, err := New([]string{"n1", "n2", "n3"}, launch, seed.NewSource(4217))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	for _, n := range c.Names() {
		if _, err := c.Start(n, 0); err != nil {
			t.Fatalf("start %s: %v", n, err)
		}
	}
	msg := protocol.NewMessage(1250, "n1", json.RawMessage(`{"op":"ping"}`))
	if _, err := c.Send("n2", 1250, msg); err != nil {
		t.Fatalf("send to n2: %v", err)
	}
	if err := c.Crash("n3"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Start("n3", 1900000); err != nil {
		t.Fatalf("restart n3: %v", err)
	}
}
