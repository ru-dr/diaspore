package lockstep

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/ru-dr/diaspore/internal/sim"
	"github.com/ru-dr/diaspore/internal/vtime"
)

// nodeOrSkip returns the path to node, skipping the test locally but failing it in CI when Node is missing.
func nodeOrSkip(t *testing.T) string {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("CI must run the mixed-language cluster, but node is not on PATH")
		}
		t.Skip("node is not installed")
	}
	return node
}

// runMixed runs a ring of four: n1 and n3 in Go, n2 and n4 in JavaScript (examples/ring-js).
func runMixed(t *testing.T, node string) ([]logLine, sim.Result, string) {
	t.Helper()
	js := filepath.Join("..", "..", "examples", "ring-js", "ring.js")
	return runCluster(t, []string{"n1", "n2", "n3", "n4"}, func(name string) []string {
		if name == "n2" || name == "n4" {
			return []string{node, js}
		}
		return []string{ringBin}
	})
}

// TestMixedLanguageRing is CP22: Go and JavaScript florets share one ring and the run lands where predicted.
func TestMixedLanguageRing(t *testing.T) {
	logs, res, _ := runMixed(t, nodeOrSkip(t))
	if len(logs) != 9 {
		t.Fatalf("want 9 hops, got %d: %+v", len(logs), logs)
	}
	// n1 (Go) starts at time 1, so hop k arrives at 1 + 100k, at n2 (JS), n3 (Go), n4 (JS), n1 (Go), ...
	order := []string{"n2", "n3", "n4", "n1"}
	for i, l := range logs {
		hop := i + 1
		want := logLine{vtime.Time(1 + 100*hop), order[i%4], fmt.Sprintf("hop=%d", hop)}
		if l != want {
			t.Fatalf("hop %d = %+v, want %+v", hop, l, want)
		}
	}
	if res.Reason != sim.StopQueueEmpty || res.Time != 901 {
		t.Fatalf("result = %+v, want queue empty at 901", res)
	}
}

// TestMixedLanguageRingRepeats: five runs of the mixed ring give identical logs and trace hashes.
// cmd/diaspore runs check-determinism itself on the JavaScript ring (CP12).
func TestMixedLanguageRingRepeats(t *testing.T) {
	node := nodeOrSkip(t)
	firstLogs, firstRes, firstHash := runMixed(t, node)
	for i := 1; i < 5; i++ {
		logs, res, hash := runMixed(t, node)
		if hash != firstHash || !reflect.DeepEqual(logs, firstLogs) || !reflect.DeepEqual(res, firstRes) {
			t.Fatalf("run %d differed from run 1", i+1)
		}
	}
}
