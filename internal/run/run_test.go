package run

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/ru-dr/diaspore/internal/config"
	"github.com/ru-dr/diaspore/internal/trace"
)

var ringBin string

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
	if msg, err := exec.Command("go", "build", "-o", ringBin, filepath.Join("..", "..", "testdata", "ring")).CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "building ring: %v\n%s", err, msg)
		os.Exit(1)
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

func TestRefusesWhatIsNotBuilt(t *testing.T) {
	for name, extra := range map[string]string{
		"workload": "workload: {type: kv, clients: 1, ops: 1}\n",
		"checkers": "workload: {type: kv, clients: 1, ops: 1}\ncheckers: [acked-writes]\n",
		"crash":    "faults:\n  - fault: crash\n    every: 1s\n    restart_after: 1s\n",
	} {
		if _, err := Seed(ringConfig(t, extra), 1, Options{}); !errors.Is(err, ErrNotBuilt) {
			t.Errorf("%s: want ErrNotBuilt, got %v", name, err)
		}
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
