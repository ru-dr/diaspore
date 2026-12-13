package run

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/ru-dr/diaspore/internal/config"
	"github.com/ru-dr/diaspore/internal/sim"
	"github.com/ru-dr/diaspore/internal/trace"
	"github.com/ru-dr/diaspore/internal/workload"
)

var ringBin, kvBin, kvnodeBin string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "diaspore-run")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	ringBin = filepath.Join(dir, "ring")
	if runtime.GOOS == "windows" {
		ringBin += ".exe"
	}
	kvBin = filepath.Join(dir, "kv")
	if runtime.GOOS == "windows" {
		kvBin += ".exe"
	}
	kvnodeBin = filepath.Join(dir, "kvnode")
	if runtime.GOOS == "windows" {
		kvnodeBin += ".exe"
	}
	for bin, src := range map[string]string{
		ringBin:   filepath.Join("testdata", "ring"),
		kvBin:     filepath.Join("testdata", "kv"),
		kvnodeBin: filepath.Join("examples", "kv"),
	} {
		if msg, err := exec.Command("go", "build", "-o", bin, filepath.Join("..", "..", src)).CombinedOutput(); err != nil {
			fmt.Fprintf(os.Stderr, "building %s: %v\n%s", src, err, msg)
			os.Exit(1)
		}
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// ringConfig is a three-node ring config with extra YAML appended.
func ringConfig(t *testing.T, extra string) *config.Config {
	t.Helper()
	src := fmt.Sprintf("version: 1\nnodes:\n  count: 3\n  command: [%q, -hops, \"30\"]\nrun:\n  duration: 10s\n%s", ringBin, extra)
	c, err := config.Parse([]byte(src), "test.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestRingOverNetwork(t *testing.T) {
	cfg := ringConfig(t, "network:\n  delay: 1ms-20ms\n")
	var buf bytes.Buffer
	res, err := Seed(cfg, 4217, Options{Trace: trace.New(&buf)})
	if err != nil {
		t.Fatal(err)
	}
	// 3 starts, the starting timer, and 30 hops.
	if res.Stats.Messages != 30 || res.Stats.Starts != 3 || res.Stats.Timers != 1 {
		t.Fatalf("unexpected stats: %+v", res.Stats)
	}
	if res.Sim.Time < 1+30*1_000 || res.Sim.Time > 1+30*20_000 {
		t.Fatalf("30 hops of 1-20 ms ended at %d us", res.Sim.Time)
	}
	if got := bytes.Count(buf.Bytes(), []byte("\n")); got != res.Sim.Steps {
		t.Fatalf("want one trace line per step with no faults, got %d lines for %d steps", got, res.Sim.Steps)
	}
}

// TestSameSeedSameHash: the whole stack, real processes included, gives one hash per seed.
func TestSameSeedSameHash(t *testing.T) {
	cfg := ringConfig(t, "network:\n  delay: 0s-50ms\nfaults:\n  - fault: duplicate\n    chance: 0.2\n")
	hash := func(s uint64) string {
		res, err := Seed(cfg, s, Options{})
		if err != nil {
			t.Fatal(err)
		}
		return res.TraceHash
	}
	a := hash(1)
	for i := 0; i < 4; i++ {
		if b := hash(1); b != a {
			t.Fatalf("run %d hashed to %s, run 1 to %s", i+2, b, a)
		}
	}
	if hash(2) == a {
		t.Fatal("seeds 1 and 2 gave the same trace")
	}
}

func TestDropStopsTheRing(t *testing.T) {
	cfg := ringConfig(t, "faults:\n  - fault: drop\n    chance: 1\n    from: n2\n")
	var buf bytes.Buffer
	res, err := Seed(cfg, 9, Options{Trace: trace.New(&buf)})
	if err != nil {
		t.Fatal(err)
	}
	// n1 -> n2 arrives; n2's send to n3 is dropped, so the ring stops after one hop.
	if res.Stats.Messages != 1 {
		t.Fatalf("want 1 delivered message, got %+v", res.Stats)
	}
	if !strings.Contains(buf.String(), `"kind":"drop"`) || !strings.Contains(buf.String(), `"rule":0`) {
		t.Fatalf("the drop and its rule should be in the trace:\n%s", buf.String())
	}
}

// TestCrashScheduleRuns: crash rules crash and restart florets on the seeded schedule, each crash in the trace (CP15).
func TestCrashScheduleRuns(t *testing.T) {
	cfg := ringConfig(t, "network:\n  delay: 1ms-20ms\nfaults:\n  - fault: crash\n    every: 50ms-100ms\n    restart_after: 10ms\n    nodes: n1\n")
	var buf bytes.Buffer
	res, err := Seed(cfg, 5, Options{Trace: trace.New(&buf)})
	if err != nil {
		t.Fatal(err)
	}
	crashes := strings.Count(buf.String(), `"kind":"crash"`)
	if res.Stats.Crashes < 50 || crashes != res.Stats.Crashes {
		t.Fatalf("10s of 50-100ms gaps should crash n1 many times, each in the trace: stats %+v, %d crash lines", res.Stats, crashes)
	}
	// Every crash restarts 10ms later, except perhaps the last, if that falls after the run ends.
	if restarts := res.Stats.Starts - 3; restarts != res.Stats.Crashes && restarts != res.Stats.Crashes-1 {
		t.Fatalf("%d crashes but %d restarts", res.Stats.Crashes, restarts)
	}
	if strings.Count(buf.String(), `"node":"n2","event":{"type":"init"`) != 1 {
		t.Fatal("only n1 may crash, so n2 starts exactly once")
	}
}

// TestPartitionCutsTheRing: n1 is cut off from 1ms, so n3's send back to n1 is lost and the ring stops (CP15).
func TestPartitionCutsTheRing(t *testing.T) {
	cfg := ringConfig(t, "network:\n  delay: 1ms\nfaults:\n  - fault: partition\n    every: 1ms\n    heal_after: 1s\n    groups: [[n1], [n2, n3]]\n")
	var buf bytes.Buffer
	res, err := Seed(cfg, 3, Options{Trace: trace.New(&buf)})
	if err != nil {
		t.Fatal(err)
	}
	// n1 sends at 1us, before the cut, so n2 gets hop 1 and n3 gets hop 2; n3's send to n1 at 2001us is cut.
	if res.Stats.Messages != 2 || res.Stats.Partitions == 0 {
		t.Fatalf("want 2 delivered messages and a partition, got %+v", res.Stats)
	}
	for _, want := range []string{
		`{"kind":"partition","step":`,
		`"time":1000,"node":"","rule":0,"groups":[["n1"],["n2","n3"]]}`,
		`"kind":"cut","step":`,
		`"time":2001,"node":"n1","from":"n3","rule":0,`,
		`{"kind":"heal","step":`,
		`"time":1001000,"node":"","rule":0,`,
	} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("trace is missing %s\n%s", want, buf.String())
		}
	}
}

// TestRuleIndexIsConfigIndex: a message rule after a crash rule keeps its config index in the trace (ADR 0018, ADR 0026).
func TestRuleIndexIsConfigIndex(t *testing.T) {
	cfg := ringConfig(t, "faults:\n  - fault: crash\n    every: 1h\n    restart_after: 1s\n  - fault: drop\n    chance: 1\n    from: n2\n")
	var buf bytes.Buffer
	if _, err := Seed(cfg, 9, Options{Trace: trace.New(&buf)}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), `"kind":"drop"`) || !strings.Contains(buf.String(), `"rule":1`) {
		t.Fatalf("the drop is faults[1]:\n%s", buf.String())
	}
}

// TestFaultScheduleSameHash: crashes and partitions keep one hash per seed through the whole stack.
func TestFaultScheduleSameHash(t *testing.T) {
	cfg := ringConfig(t, "network:\n  delay: 1ms-20ms\nfaults:\n  - fault: crash\n    every: 20ms-80ms\n    restart_after: 5ms-10ms\n  - fault: partition\n    every: 30ms-90ms\n    heal_after: 10ms-40ms\n")
	hash := func(s uint64) string {
		res, err := Seed(cfg, s, Options{})
		if err != nil {
			t.Fatal(err)
		}
		return res.TraceHash
	}
	a := hash(11)
	if b := hash(11); b != a {
		t.Fatalf("the same seed hashed to %s and %s", a, b)
	}
	if hash(12) == a {
		t.Fatal("seeds 11 and 12 gave the same trace")
	}
}

// TestWrapSeesEveryEvent: Options.Wrap gets the handler, so a sweep can time a run without changing it (CP25b).
func TestWrapSeesEveryEvent(t *testing.T) {
	cfg := ringConfig(t, "")
	plain, err := Seed(cfg, 3, Options{})
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	wrapped, err := Seed(cfg, 3, Options{Wrap: func(h sim.Handler) sim.Handler {
		return func(s *sim.Sim, ev sim.Event) error {
			seen++
			return h(s, ev)
		}
	}})
	if err != nil {
		t.Fatal(err)
	}
	if seen != plain.Sim.Steps || wrapped.TraceHash != plain.TraceHash {
		t.Fatalf("wrap saw %d of %d events, hashes %s and %s", seen, plain.Sim.Steps, wrapped.TraceHash, plain.TraceHash)
	}
}

func TestStderrPerNode(t *testing.T) {
	got := map[string]*bytes.Buffer{}
	_, err := Seed(ringConfig(t, ""), 3, Options{Stderr: func(node string) io.Writer {
		b := &bytes.Buffer{}
		got[node] = b
		return b
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("want a stderr writer for each of 3 nodes, got %v", got)
	}
}

// kvConfig runs the kv test floret with a workload.
func kvConfig(t *testing.T, extra string) *config.Config {
	t.Helper()
	src := fmt.Sprintf("version: 1\nnodes:\n  count: 3\n  command: %q\nnetwork:\n  delay: 1ms-5ms\nworkload:\n  type: kv\n  clients: 3\n  ops: 40\nrun:\n  duration: 30s\n%s", kvBin, extra)
	c, err := config.Parse([]byte(src), "test.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestWorkloadWritesHistory(t *testing.T) {
	var hist bytes.Buffer
	res, err := Seed(kvConfig(t, ""), 11, Options{History: &hist})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.History) != 40 || strings.Count(hist.String(), "\n") != 40 {
		t.Fatalf("want 40 history entries and lines, got %d and:\n%s", len(res.History), hist.String())
	}
	for _, e := range res.History {
		if e.Outcome != workload.OK {
			t.Fatalf("fault-free run, want ok: %+v", e)
		}
	}

	var again bytes.Buffer
	res2, err := Seed(kvConfig(t, ""), 11, Options{History: &again})
	if err != nil {
		t.Fatal(err)
	}
	if again.String() != hist.String() || res2.TraceHash != res.TraceHash {
		t.Fatal("the same seed gave a different history or trace hash")
	}
}

func TestWorkloadUnderDrops(t *testing.T) {
	res, err := Seed(kvConfig(t, "faults:\n  - fault: drop\n    chance: 0.3\n"), 5, Options{})
	if err != nil {
		t.Fatal(err)
	}
	unknown := 0
	for _, e := range res.History {
		if e.Outcome == workload.Unknown {
			unknown++
		}
	}
	if len(res.History) != 40 || unknown == 0 {
		t.Fatalf("want 40 entries with some unknown, got %d entries, %d unknown", len(res.History), unknown)
	}
}

// kvnodeConfig runs the example kv floret (CP17) with the given planted bug and a workload, with extra YAML appended.
func kvnodeConfig(t *testing.T, bug string, clients int, extra string) *config.Config {
	t.Helper()
	src := fmt.Sprintf("version: 1\nnodes:\n  count: 3\n  command: [%q, -bug, %q]\nnetwork:\n  delay: 1ms-20ms\nworkload:\n  type: kv\n  clients: %d\n  ops: 100\nrun:\n  duration: 60s\n%s", kvnodeBin, bug, clients, extra)
	c, err := config.Parse([]byte(src), "test.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// TestKVNodeFaultFree is CP17's done-when: fault-free runs of the example floret are clean.
// With one client, requests never overlap, so every get must return the last put to its key.
// The flush bug needs a crash, so it is clean here too. The stale-reads bug is not: see TestKVNodeStaleReads.
func TestKVNodeFaultFree(t *testing.T) {
	for _, bug := range []string{"flush", "none"} {
		testKVNodeFaultFree(t, bug)
	}
}

func testKVNodeFaultFree(t *testing.T, bug string) {
	for _, clients := range []int{1, 3} {
		for seed := uint64(1); seed <= 5; seed++ {
			res, err := Seed(kvnodeConfig(t, bug, clients, ""), seed, Options{})
			if err != nil {
				t.Fatalf("clients=%d seed %d: %v", clients, seed, err)
			}
			if len(res.History) != 100 {
				t.Fatalf("clients=%d seed %d: want 100 entries, got %d", clients, seed, len(res.History))
			}
			last := map[string]*string{}
			reads := 0
			for _, e := range res.History {
				if e.Outcome != workload.OK {
					t.Fatalf("clients=%d seed %d: fault-free run, want ok: %+v", clients, seed, e)
				}
				if clients > 1 {
					continue
				}
				switch e.Op {
				case "put":
					last[e.Key] = e.Value
				case "get":
					if !sameValue(e.Value, last[e.Key]) {
						t.Fatalf("seed %d: get %s read %v, last put wrote %v", seed, e.Key, deref(e.Value), deref(last[e.Key]))
					}
					if e.Value != nil {
						reads++
					}
				}
			}
			if clients == 1 && reads == 0 {
				t.Fatalf("seed %d: no get read a written value, so the check proved nothing", seed)
			}
		}
	}
}

// TestKVNodeSameSeedSameRun stands in for check-determinism (CP12): the example floret gives the same
// history and trace hash every time it runs one seed.
func TestKVNodeSameSeedSameRun(t *testing.T) {
	var first bytes.Buffer
	res, err := Seed(kvnodeConfig(t, "flush", 3, ""), 7, Options{History: &first})
	if err != nil {
		t.Fatal(err)
	}
	for i := 2; i <= 5; i++ {
		var again bytes.Buffer
		res2, err := Seed(kvnodeConfig(t, "flush", 3, ""), 7, Options{History: &again})
		if err != nil {
			t.Fatal(err)
		}
		if again.String() != first.String() || res2.TraceHash != res.TraceHash {
			t.Fatalf("run %d of seed 7 gave a different history or trace hash", i)
		}
	}
}

// TestKVNodeStaleReads checks the stale-reads bug needs only slow messages, no crash. One client never
// overlaps its own requests, so every get should return the last put to its key. With one message in ten
// delayed 50-150 ms, the stale-reads floret breaks that and the correct one does not.
func TestKVNodeStaleReads(t *testing.T) {
	const slow = "faults:\n  - fault: delay\n    chance: 0.1\n    amount: 50ms-150ms\n"
	for bug, wantStale := range map[string]bool{"stale-reads": true, "none": false} {
		stale := 0
		for seed := uint64(1); seed <= 5; seed++ {
			res, err := Seed(kvnodeConfig(t, bug, 1, slow), seed, Options{})
			if err != nil {
				t.Fatalf("%s seed %d: %v", bug, seed, err)
			}
			last := map[string]*string{}
			for _, e := range res.History {
				switch {
				case e.Outcome != workload.OK:
					t.Fatalf("%s seed %d: no drops or crashes, want ok: %+v", bug, seed, e)
				case e.Op == "put":
					last[e.Key] = e.Value
				case !sameValue(e.Value, last[e.Key]):
					stale++
				}
			}
		}
		if (stale > 0) != wantStale {
			t.Errorf("%s: %d stale reads in five seeds, want stale reads: %v", bug, stale, wantStale)
		}
	}
}

// TestAckedWritesChecker is CP18's done-when for what can run today: clean runs pass, and the stale-reads bug
// fails on some seed. The flush bug needs crash schedules (CP15); internal/check tests its history by hand.
func TestAckedWritesChecker(t *testing.T) {
	const slow = "faults:\n  - fault: delay\n    chance: 0.1\n    amount: 50ms-150ms\ncheckers: [acked-writes]\n"
	for bug, wantFail := range map[string]bool{"stale-reads": true, "none": false, "flush": false} {
		failed := 0
		for seed := uint64(1); seed <= 10; seed++ {
			res, err := Seed(kvnodeConfig(t, bug, 3, slow), seed, Options{})
			if err != nil {
				t.Fatalf("%s seed %d: %v", bug, seed, err)
			}
			if len(res.Checks) != 1 || res.Checks[0].Checker != "acked-writes" {
				t.Fatalf("%s seed %d: want one acked-writes result, got %+v", bug, seed, res.Checks)
			}
			if res.Failed() {
				failed++
				if !wantFail {
					t.Errorf("%s seed %d: %v", bug, seed, res.Checks[0].Violations[0])
				}
			}
		}
		if wantFail && failed == 0 {
			t.Errorf("%s: no seed in 1-10 failed acked-writes", bug)
		}
		t.Logf("%s: %d of 10 seeds failed", bug, failed)
	}
}

// TestAckedWritesNoFalseAlarms runs the correct floret under every message fault at once. Drops give unknown
// outcomes and duplicates give late copies of puts, which is where a checker could blame a correct system.
// Without the primary skipping duplicate puts (examples/kv), seeds 56, 58, 66, 84, and 88 fail here.
func TestAckedWritesNoFalseAlarms(t *testing.T) {
	const faults = "faults:\n  - fault: delay\n    chance: 0.1\n    amount: 50ms-150ms\n  - fault: drop\n    chance: 0.05\n  - fault: duplicate\n    chance: 0.1\ncheckers: [acked-writes]\n"
	unknown := 0
	for seed := uint64(1); seed <= 100; seed++ {
		res, err := Seed(kvnodeConfig(t, "none", 3, faults), seed, Options{})
		if err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
		if res.Failed() {
			t.Errorf("seed %d: %v", seed, res.Checks[0].Violations[0])
		}
		for _, e := range res.History {
			if e.Outcome == workload.Unknown {
				unknown++
			}
		}
	}
	if unknown == 0 {
		t.Fatal("no unknown outcomes in 100 seeds, so the faults tested nothing")
	}
	t.Logf("%d unknown outcomes in 100 seeds", unknown)
}

func sameValue(a, b *string) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && *a == *b)
}

func deref(p *string) string {
	if p == nil {
		return "<none>"
	}
	return *p
}

// TestLinearizabilityChecker is CP21's done-when: the checker is turned on by name in the config. Both planted bugs
// fail it on some seed, and the correct floret never does, under every message fault and crashes at once (ADR 0032).
func TestLinearizabilityChecker(t *testing.T) {
	const slow = "faults:\n  - fault: delay\n    chance: 0.1\n    amount: 50ms-150ms\n"
	const crash = "faults:\n  - fault: crash\n    every: 500ms-2s\n    restart_after: 100ms-1s\n    nodes: [n1]\n"
	const all = "faults:\n  - fault: delay\n    chance: 0.1\n    amount: 50ms-150ms\n  - fault: drop\n    chance: 0.05\n" +
		"  - fault: duplicate\n    chance: 0.1\n  - fault: crash\n    every: 500ms-2s\n    restart_after: 100ms-1s\n    nodes: [n1]\n"
	const checkers = "checkers: [acked-writes, linearizability]\n"
	for _, c := range []struct {
		bug, faults string
		seeds       uint64
		wantFail    bool
	}{
		{"stale-reads", slow, 10, true},
		{"flush", crash, 20, true},
		{"none", all, 100, false},
	} {
		linFailed, ackedOnly := 0, 0
		for seed := uint64(1); seed <= c.seeds; seed++ {
			res, err := Seed(kvnodeConfig(t, c.bug, 3, c.faults+checkers), seed, Options{})
			if err != nil {
				t.Fatalf("%s seed %d: %v", c.bug, seed, err)
			}
			if len(res.Checks) != 2 || res.Checks[1].Checker != "linearizability" {
				t.Fatalf("%s seed %d: want acked-writes and linearizability results, got %+v", c.bug, seed, res.Checks)
			}
			acked, lin := !res.Checks[0].Passed(), !res.Checks[1].Passed()
			if lin {
				linFailed++
				if !c.wantFail {
					t.Errorf("%s seed %d: false alarm: %v", c.bug, seed, res.Checks[1].Violations[0])
				}
			}
			// Linearizability is the stronger rule: every history acked-writes rejects, it rejects too.
			if acked && !lin {
				ackedOnly++
				t.Errorf("%s seed %d: acked-writes failed but linearizability passed: %v", c.bug, seed, res.Checks[0].Violations[0])
			}
		}
		if c.wantFail && linFailed == 0 {
			t.Errorf("%s: no seed in 1-%d failed linearizability", c.bug, c.seeds)
		}
		t.Logf("%s: %d of %d seeds failed linearizability", c.bug, linFailed, c.seeds)
	}
}
