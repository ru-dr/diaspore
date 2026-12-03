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
	"testing"

	"github.com/ru-dr/diaspore/internal/floret"
	"github.com/ru-dr/diaspore/internal/protocol"
	"github.com/ru-dr/diaspore/internal/seed"
)

// The CP8 process driver must satisfy Node without any adapter (ADR 0012).
var _ Node = (*floret.Process)(nil)

// echoBin is the raw echo floret built once in TestMain.
var echoBin string

// TestMain builds the echo test floret for the real-process test.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "diaspore-capitulum")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	echoBin = filepath.Join(dir, "echo")
	if runtime.GOOS == "windows" {
		echoBin += ".exe"
	}
	build := exec.Command("go", "build", "-o", echoBin, filepath.Join("..", "..", "testdata", "echo"))
	if msg, err := build.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "building echo: %v\n%s", err, msg)
		os.Exit(1)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// fakeNode is an in-memory floret that records what the capitulum sends it.
type fakeNode struct {
	inits  []protocol.Init
	sent   []any
	killed bool
	closed bool
}

func (f *fakeNode) SendInit(i protocol.Init) (*protocol.Done, error) {
	f.inits = append(f.inits, i)
	v := protocol.Version
	return &protocol.Done{Type: protocol.TypeDone, Protocol: &v}, nil
}

func (f *fakeNode) Send(e any) (*protocol.Done, error) {
	f.sent = append(f.sent, e)
	return &protocol.Done{Type: protocol.TypeDone}, nil
}

func (f *fakeNode) Kill() error {
	f.killed = true
	return nil
}

func (f *fakeNode) Close() error {
	f.closed = true
	return nil
}

// fakes launches fake nodes and remembers every one, in launch order.
type fakes struct {
	started []*fakeNode
}

func (l *fakes) launch(string) (Node, error) {
	n := &fakeNode{}
	l.started = append(l.started, n)
	return n, nil
}

// newFake builds a capitulum of n1, n2, n3 on fake nodes with master seed 4217.
func newFake(t *testing.T) (*Capitulum, *fakes) {
	t.Helper()
	l := &fakes{}
	c, err := New([]string{"n1", "n2", "n3"}, l.launch, seed.NewSource(4217))
	if err != nil {
		t.Fatal(err)
	}
	return c, l
}

// TestInitHasPeersInFixedOrder: peers are the other nodes in config order, never the node itself.
func TestInitHasPeersInFixedOrder(t *testing.T) {
	c, l := newFake(t)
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
		c, l := newFake(t)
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
	c, l := newFake(t)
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

// TestSendToDownNode: a node that is not running gets no events.
func TestSendToDownNode(t *testing.T) {
	c, _ := newFake(t)
	if _, err := c.Send("n2", protocol.NewTimer(10, "election")); !errors.Is(err, ErrDown) {
		t.Fatalf("want ErrDown before start, got %v", err)
	}
	if _, err := c.Start("n2", 0); err != nil {
		t.Fatal(err)
	}
	if err := c.Crash("n2"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Send("n2", protocol.NewTimer(20, "election")); !errors.Is(err, ErrDown) {
		t.Fatalf("want ErrDown after crash, got %v", err)
	}
}

// TestUnknownAndDuplicateNames: names must be known, unique and not empty.
func TestUnknownAndDuplicateNames(t *testing.T) {
	c, _ := newFake(t)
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
	c, _ := newFake(t)
	if _, err := c.Start("n1", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Start("n1", 5); err == nil {
		t.Fatal("starting a running node should fail")
	}
}

// TestCloseStopsEveryNode: Close stops all running nodes.
func TestCloseStopsEveryNode(t *testing.T) {
	c, l := newFake(t)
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

// TestRealFlorets drives three real echo processes through the capitulum.
func TestRealFlorets(t *testing.T) {
	launch := func(name string) (Node, error) {
		return floret.Start(floret.Config{Name: name, Command: []string{echoBin}})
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
	if _, err := c.Send("n2", msg); err != nil {
		t.Fatalf("send to n2: %v", err)
	}
	if err := c.Crash("n3"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Start("n3", 1900000); err != nil {
		t.Fatalf("restart n3: %v", err)
	}
}
