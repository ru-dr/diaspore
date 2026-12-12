package main

// These tests run the real kv binary under Diaspore's lockstep driver. Crash schedules are CP15, so each
// test schedules its crash and restart by hand. main.go imports nothing from internal/; only the tests do.

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/ru-dr/diaspore/internal/capitulum"
	"github.com/ru-dr/diaspore/internal/floret"
	"github.com/ru-dr/diaspore/internal/lockstep"
	"github.com/ru-dr/diaspore/internal/protocol"
	"github.com/ru-dr/diaspore/internal/seed"
	"github.com/ru-dr/diaspore/internal/sim"
	"github.com/ru-dr/diaspore/internal/trace"
	"github.com/ru-dr/diaspore/internal/vtime"
)

var kvBin string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "diaspore-kv")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	kvBin = filepath.Join(dir, "kvnode")
	if runtime.GOOS == "windows" {
		kvBin += ".exe"
	}
	if msg, err := exec.Command("go", "build", "-o", kvBin, ".").CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "building kv: %v\n%s", err, msg)
		os.Exit(1)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// clientReply is a reply a floret sent to client c1, with the time it arrived.
type clientReply struct {
	Time  vtime.Time
	Op    string  `json:"op"`
	Req   uint64  `json:"req"`
	Value *string `json:"value"`
}

// cluster runs three kv nodes, n1 to n3, started with -bug set to bug, and every message takes 1 ms.
// Client c1's requests and any crashes or restarts are the events given. It returns what c1 got back, by request id.
func cluster(t *testing.T, bug string, events ...sim.Event) map[uint64]clientReply {
	t.Helper()
	return clusterRoute(t, bug, lockstep.Fixed(1000), events...)
}

// clusterRoute is cluster with the given network.
func clusterRoute(t *testing.T, bug string, route lockstep.Router, events ...sim.Event) map[uint64]clientReply {
	t.Helper()
	cmd := []string{kvBin, "-bug", bug}
	launch := func(name string) (capitulum.Node, error) {
		return floret.Start(floret.Config{Name: name, Command: cmd})
	}
	c, err := capitulum.New([]string{"n1", "n2", "n3"}, launch, seed.NewSource(1))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := c.AddClients("c1"); err != nil {
		t.Fatal(err)
	}

	got := map[uint64]clientReply{}
	d, err := lockstep.New(lockstep.Config{
		Capitulum: c,
		Route:     route,
		OnClient: func(s *sim.Sim, ev sim.Event) error {
			var r clientReply
			if err := json.Unmarshal([]byte(ev.Message.Body), &r); err != nil {
				return err
			}
			if _, dup := got[r.Req]; dup {
				return fmt.Errorf("two replies to req %d", r.Req)
			}
			r.Time = ev.Time
			got[r.Req] = r
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	s := sim.New(10_000_000)
	for _, n := range c.Names() {
		events = append(events, sim.NewStart(0, n))
	}
	for _, ev := range events {
		if err := s.Schedule(ev); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Run(d.Handle); err != nil {
		t.Fatalf("run: %v", err)
	}
	return got
}

func put(at vtime.Time, node string, req uint64, key, value string) sim.Event {
	return sim.NewMessage(at, node, "c1", fmt.Sprintf(`{"op":"put","req":%d,"key":%q,"value":%q}`, req, key, value))
}

func get(at vtime.Time, node string, req uint64, key string) sim.Event {
	return sim.NewMessage(at, node, "c1", fmt.Sprintf(`{"op":"get","req":%d,"key":%q}`, req, key))
}

func value(r clientReply) string {
	if r.Value == nil {
		return "<none>"
	}
	return *r.Value
}

// TestWritesReadBack is the build guide's first CP17 check: with no faults, every write can be read back,
// whichever node the client asks.
func TestWritesReadBack(t *testing.T) {
	for _, bug := range []string{bugFlush, bugStaleReads, bugNone} {
		t.Run(bug, func(t *testing.T) {
			got := cluster(t, bug,
				put(10, "n1", 1, "x", "a"),
				put(20, "n2", 2, "y", "b"), // n2 forwards to the primary
				put(30, "n3", 3, "x", "c"),
				get(100_000, "n1", 4, "x"),
				get(100_010, "n2", 5, "y"),
				get(100_020, "n3", 6, "x"),
				get(100_030, "n3", 7, "missing"),
			)
			want := map[uint64]string{1: "put_ok", 2: "put_ok", 3: "put_ok", 4: "c", 5: "b", 6: "c", 7: "<none>"}
			for req, w := range want {
				r, ok := got[req]
				switch {
				case !ok:
					t.Errorf("req %d: no reply", req)
				case req <= 3 && r.Op != w:
					t.Errorf("req %d: got %s, want %s", req, r.Op, w)
				case req > 3 && (r.Op != "get_ok" || value(r) != w):
					t.Errorf("req %d: got %s %s, want get_ok %s", req, r.Op, value(r), w)
				}
			}
		})
	}
}

// TestFlushBug shows the flush bug and the timing it needs. The put to n1 at 10 is acked at 3010, after
// one round trip to a follower. The buggy primary saves it only when its flush timer fires at 50010.
func TestFlushBug(t *testing.T) {
	cases := []struct {
		name    string
		bug     string
		crashAt vtime.Time
		want    string
	}{
		{"crash before flush loses the acked write", bugFlush, 20_000, "<none>"},
		{"crash after flush keeps it", bugFlush, 60_000, "a"},
		{"no bug keeps it", bugNone, 20_000, "a"},
		{"stale-reads keeps it", bugStaleReads, 20_000, "a"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := cluster(t, tc.bug,
				put(10, "n1", 1, "x", "a"),
				sim.NewCrash(tc.crashAt, "n1"),
				sim.NewStart(tc.crashAt+10_000, "n1"),
				get(tc.crashAt+20_000, "n1", 2, "x"),
			)
			if r := got[1]; r.Op != "put_ok" || r.Time != 3010 {
				t.Fatalf("put: got %+v, want put_ok at 3010", r)
			}
			if r := got[2]; r.Op != "get_ok" || value(r) != tc.want {
				t.Fatalf("get after restart: got %s %s, want get_ok %s", r.Op, value(r), tc.want)
			}
		})
	}
}

// TestDuplicateConfirmationAnswersOnce checks a put is answered once when a follower's confirmation arrives twice.
func TestDuplicateConfirmationAnswersOnce(t *testing.T) {
	got := cluster(t, bugNone,
		put(10, "n1", 1, "x", "a"),
		// A second confirmation from n2 for the same put, as a duplicating network would deliver.
		sim.NewMessage(5000, "n1", "n2", `{"op":"replicated","client":"c1","req":1}`),
	)
	if len(got) != 1 || got[1].Op != "put_ok" {
		t.Fatalf("want one put_ok, got %+v", got)
	}
}

// TestStaleReadsBug shows the stale-reads bug. Messages to n3 take 100 ms, so n3 is behind. The put to n1
// at 10 is acked at 3010 once n2 confirms, and a get sent to n3 at 5000 comes after that ack. With the bug,
// n3 answers from its own copy, which does not have x until 100010. Without it, n3 forwards the get to n1.
func TestStaleReadsBug(t *testing.T) {
	slowN3 := func(now vtime.Time, from string, s protocol.Send) ([]sim.Event, []trace.Line) {
		delay := vtime.Time(1000)
		if s.To == "n3" {
			delay = 100_000
		}
		return []sim.Event{sim.NewMessage(now+delay, s.To, from, string(s.Body))}, nil
	}
	for bug, want := range map[string]string{bugStaleReads: "<none>", bugNone: "a", bugFlush: "a"} {
		t.Run(bug, func(t *testing.T) {
			got := clusterRoute(t, bug, slowN3,
				put(10, "n1", 1, "x", "a"),
				get(5000, "n3", 2, "x"),
			)
			if r := got[1]; r.Op != "put_ok" || r.Time != 3010 {
				t.Fatalf("put: got %+v, want put_ok at 3010", r)
			}
			if r := got[2]; r.Op != "get_ok" || value(r) != want {
				t.Fatalf("get after the ack: got %s %s, want get_ok %s", r.Op, value(r), want)
			}
		})
	}
}

// TestLateDuplicatePutSkipped checks a put delivered twice is applied once. The copy of req 1 arrives after
// req 2 has overwritten x, so applying it again would bring back the old value. The primary remembers the
// last put per client in store, so it also skips the copy after a crash and restart.
func TestLateDuplicatePutSkipped(t *testing.T) {
	for _, crash := range []bool{false, true} {
		t.Run(fmt.Sprintf("crash=%v", crash), func(t *testing.T) {
			events := []sim.Event{
				put(10, "n1", 1, "x", "a"),
				put(10_000, "n1", 2, "x", "b"),
				put(20_000, "n1", 1, "x", "a"), // the late copy, straight to the primary
				put(21_000, "n2", 1, "x", "a"), // and one through a follower
				get(30_000, "n1", 3, "x"),
			}
			if crash {
				events = append(events, sim.NewCrash(15_000, "n1"), sim.NewStart(16_000, "n1"))
			}
			got := cluster(t, bugNone, events...)
			if got[1].Op != "put_ok" || got[2].Op != "put_ok" {
				t.Fatalf("puts: got %+v and %+v, want put_ok for both", got[1], got[2])
			}
			if r := got[3]; r.Op != "get_ok" || value(r) != "b" {
				t.Fatalf("get after the late copy: got %s %s, want get_ok b", r.Op, value(r))
			}
		})
	}
}
