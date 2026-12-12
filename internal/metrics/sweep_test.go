package metrics

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/ru-dr/diaspore/internal/sim"
)

var t0 = time.Unix(1_000, 0)

func at(sec float64) time.Time { return t0.Add(time.Duration(sec * float64(time.Second))) }

// mockSweep is three seeds on two workers with known times, added out of order:
// w1 runs seed 1 (0s to 2s) then seed 2 (2s to 4s); w2 runs seed 3 (0s to 3s), then idles.
func mockSweep() *Sweep {
	s := NewSweep()
	s.Add(SeedStat{Seed: 3, Worker: "w2", Start: at(0), Wall: 3 * time.Second, Events: 150, FloretWait: 1 * time.Second, Failed: true})
	s.Add(SeedStat{Seed: 1, Worker: "w1", Start: at(0), Wall: 2 * time.Second, Events: 100, FloretWait: 1500 * time.Millisecond})
	s.Add(SeedStat{Seed: 2, Worker: "w1", Start: at(2), Wall: 2 * time.Second, Events: 100, FloretWait: 1 * time.Second, Failed: true})
	return s
}

// TestSweepSummaryMath checks every number against the mock worked out by hand.
func TestSweepSummaryMath(t *testing.T) {
	got := mockSweep().Summary()
	if got.Seeds != 3 || got.Workers != 2 || got.WallSeconds != 4 {
		t.Fatalf("seeds %d, workers %d, wall %v; want 3, 2, 4", got.Seeds, got.Workers, got.WallSeconds)
	}
	if got.SeedsPerSec != 0.75 {
		t.Errorf("seeds/s = %v, want 3 seeds / 4s = 0.75", got.SeedsPerSec)
	}
	if got.EventsPerSec != 50 {
		t.Errorf("events/s = %v, want 350 events / 7s of seed time = 50", got.EventsPerSec)
	}
	if got.FloretWaitShare != 0.5 {
		t.Errorf("floret wait share = %v, want 3.5s / 7s = 0.5", got.FloretWaitShare)
	}
	if !reflect.DeepEqual(got.FailedSeeds, []uint64{2, 3}) {
		t.Errorf("failed seeds = %v, want [2 3], sorted", got.FailedSeeds)
	}
	want := map[string]WorkerStat{
		"w1": {Seeds: 2, BusySeconds: 4, Utilization: 1},
		"w2": {Seeds: 1, BusySeconds: 3, Utilization: 0.75},
	}
	if !reflect.DeepEqual(got.ByWorker, want) {
		t.Errorf("by worker = %+v, want %+v", got.ByWorker, want)
	}
	if got.SeedWall.Count != 3 || got.SeedWall.P50US != 2e6 || got.SeedWall.MaxUS != 3e6 {
		t.Errorf("seed wall = %+v, want 3 seeds, p50 2s, max 3s", got.SeedWall)
	}
}

func TestEmptySweep(t *testing.T) {
	got := NewSweep().Summary()
	if got.Seeds != 0 || got.SeedsPerSec != 0 || got.FailedSeeds == nil || len(got.ByWorker) != 0 {
		t.Fatalf("an empty sweep should be all zeros with an empty failed list, got %+v", got)
	}
}

// TestSweepAddFromManyWorkers: workers add at the same time; run with -race.
func TestSweepAddFromManyWorkers(t *testing.T) {
	s := NewSweep()
	var wg sync.WaitGroup
	for w := 0; w < 8; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			for i := 0; i < 100; i++ {
				s.Add(SeedStat{Seed: uint64(w*100 + i), Worker: fmt.Sprintf("w%d", w), Start: at(float64(i)), Wall: time.Second})
			}
		}(w)
	}
	wg.Wait()
	got := s.Summary()
	if got.Seeds != 800 || got.Workers != 8 || got.ByWorker["w3"].Seeds != 100 {
		t.Fatalf("want 800 seeds from 8 workers, 100 each, got %d from %d", got.Seeds, got.Workers)
	}
}

// TestHookTimesARun: Hook's wrapper times the handler it is given, the way run.Seed installs it.
func TestHookTimesARun(t *testing.T) {
	wrap, rec := Hook()
	h := wrap(func(s *sim.Sim, ev sim.Event) error {
		time.Sleep(time.Millisecond)
		return nil
	})
	s := sim.New(100)
	for i := 0; i < 3; i++ {
		if err := s.Schedule(sim.NewStart(0, fmt.Sprintf("n%d", i))); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Run(h); err != nil {
		t.Fatal(err)
	}
	if rec.Summary().Events != 3 || rec.Busy() < 3*time.Millisecond {
		t.Fatalf("want 3 events and at least 3ms busy, got %d and %v", rec.Summary().Events, rec.Busy())
	}
}

func TestWriteSweepJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sweep.json")
	if err := WriteJSON(path, mockSweep().Summary()); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var back SweepSummary
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatal(err)
	}
	if back.SeedsPerSec != 0.75 || back.ByWorker["w2"].Utilization != 0.75 {
		t.Fatalf("read back %+v", back)
	}
}
