package dandelion

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"sync"
	"testing"

	"github.com/ru-dr/diaspore/internal/config"
)

// kvDir holds the example kv floret, built once in TestMain.
var kvDir string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "dandelion-test")
	if err != nil {
		panic(err)
	}
	bin := filepath.Join(dir, "kvnode")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	if msg, err := exec.Command("go", "build", "-o", bin, filepath.Join("..", "..", "examples", "kv")).CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "building kv: %v\n%s", err, msg)
		os.Exit(1)
	}
	kvDir = dir
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// kvConfig is the example kv floret with the flush bug and crashes on the primary, so some seeds lose an acked write.
func kvConfig(t testing.TB) *config.Config {
	t.Helper()
	bin := "./kvnode"
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	yaml := "version: 1\nnodes:\n  count: 3\n  command: " + bin + "\nnetwork:\n  delay: 1ms-20ms\n" +
		"workload:\n  type: kv\n  clients: 3\n  ops: 100\nfaults:\n  - fault: crash\n    every: 500ms-2s\n    restart_after: 100ms-1s\n    nodes: [n1]\n" +
		"checkers: [acked-writes]\nrun:\n  duration: 30s\n"
	cfg, err := config.Parse([]byte(yaml), "kv.yaml")
	if err != nil {
		t.Fatal(err)
	}
	cfg.Dir = kvDir
	return cfg
}

// sweepHashes runs a sweep and returns every seed's trace hash with the failing seeds.
func sweepHashes(t *testing.T, cfg *config.Config, r Range, workers int) (map[uint64]string, []uint64) {
	t.Helper()
	var mu sync.Mutex
	hashes := map[uint64]string{}
	res, err := Sweep(context.Background(), cfg, r, Options{Workers: workers, OnSeed: func(o Outcome) {
		mu.Lock()
		hashes[o.Stat.Seed] = o.TraceHash
		mu.Unlock()
	}})
	if err != nil {
		t.Fatal(err)
	}
	if res.Ran != r.Len() || uint64(len(hashes)) != r.Len() {
		t.Fatalf("%d workers: ran %d seeds, saw %d, want %d", workers, res.Ran, len(hashes), r.Len())
	}
	var failed []uint64
	for _, f := range res.Failed {
		failed = append(failed, f.Seed)
	}
	if got := res.Metrics.Summary().FailedSeeds; !reflect.DeepEqual(got, append([]uint64{}, failed...)) {
		t.Fatalf("metrics list failed seeds %v, the sweep found %v", got, failed)
	}
	return hashes, failed
}

// TestParallelMatchesSerial: a sweep finds the same failing seeds, and every seed the same trace hash, at any
// number of workers (CP20). E2 showed 0 mismatches in 6,000 runs of the stand-in; the dandelion must match.
func TestParallelMatchesSerial(t *testing.T) {
	cfg := kvConfig(t)
	r := Range{1, 40}
	serialHashes, serialFailed := sweepHashes(t, cfg, r, 1)
	if len(serialFailed) == 0 {
		t.Fatal("the serial sweep found no failing seed; the test needs the planted bug to show")
	}
	for _, workers := range []int{2, 4, 8} {
		hashes, failed := sweepHashes(t, cfg, r, workers)
		if !reflect.DeepEqual(failed, serialFailed) {
			t.Errorf("%d workers found %v, serial found %v", workers, failed, serialFailed)
		}
		for s, h := range serialHashes {
			if hashes[s] != h {
				t.Errorf("%d workers: seed %d hash %s, serial %s", workers, s, hashes[s], h)
			}
		}
	}
}

func TestFirstStopsEarly(t *testing.T) {
	cfg := kvConfig(t)
	res, err := Sweep(context.Background(), cfg, Range{1, 200}, Options{Workers: 2, First: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Failed) == 0 || res.Ran >= 200 {
		t.Fatalf("ran %d seeds and found %d failures; want a stop soon after the first", res.Ran, len(res.Failed))
	}
}

func TestParseRange(t *testing.T) {
	for in, want := range map[string]Range{"1-500": {1, 500}, "7": {7, 7}, "0-0": {0, 0}} {
		got, err := ParseRange(in)
		if err != nil || got != want {
			t.Errorf("%q: got %v, %v; want %v", in, got, err, want)
		}
	}
	for _, in := range []string{"", "a-b", "5-1", "-3", "1-", "0-18446744073709551615"} {
		if _, err := ParseRange(in); err == nil {
			t.Errorf("%q: no error", in)
		}
	}
}
