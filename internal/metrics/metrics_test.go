package metrics

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ru-dr/diaspore/internal/sim"
)

// TestSummarizePercentiles checks the math on 1 to 100 microseconds.
func TestSummarizePercentiles(t *testing.T) {
	var ds []time.Duration
	for i := 100; i >= 1; i-- {
		ds = append(ds, time.Duration(i)*time.Microsecond)
	}
	got := summarize(ds)
	want := Latency{Count: 100, MeanUS: 50.5, P50US: 50, P95US: 95, P99US: 99, MaxUS: 100}
	if got != want {
		t.Fatalf("summarize = %+v, want %+v", got, want)
	}
	if (summarize(nil) != Latency{}) {
		t.Fatal("an empty list should summarize to zeros")
	}
}

// TestWrapCountsByKindAndPassesErrors: every event is counted under its kind, and errors still stop the run.
func TestWrapCountsByKindAndPassesErrors(t *testing.T) {
	stop := errors.New("stop")
	handled := 0
	h, rec := Wrap(func(s *sim.Sim, ev sim.Event) error {
		handled++
		if handled == 3 {
			return stop
		}
		return nil
	})
	s := sim.New(1000)
	for _, ev := range []sim.Event{sim.NewStart(0, "n1"), sim.NewMessage(5, "n1", "c1", `{}`), sim.NewCrash(9, "n1"), sim.NewTimer(20, "n1", "t", 1)} {
		if err := s.Schedule(ev); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Run(h); !errors.Is(err, stop) {
		t.Fatalf("want the handler's error, got %v", err)
	}
	sum := rec.Summary()
	if sum.Events != 3 || sum.ByKind["start"].Count != 1 || sum.ByKind["message"].Count != 1 || sum.ByKind["crash"].Count != 1 {
		t.Fatalf("unexpected counts: %+v", sum)
	}
	if _, ok := sum.ByKind["timer"]; ok {
		t.Fatal("the timer never ran, so it should not be counted")
	}
}

// TestWriteJSON writes a summary that reads back the same.
func TestWriteJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "runs", "metrics.json")
	in := Summary{Events: 7, ByKind: map[string]Latency{"message": {Count: 7, MeanUS: 12}}}
	if err := WriteJSON(path, in); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var out Summary
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	if out.Events != 7 || out.ByKind["message"].MeanUS != 12 {
		t.Fatalf("read back %+v", out)
	}
}
