// Package metrics measures a run in real time, outside the simulation (CP25a, ADR 0015).
package metrics

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/ru-dr/diaspore/internal/lockstep"
	"github.com/ru-dr/diaspore/internal/sim"
)

// Recorder collects how long each event took to handle, in real time. Nothing it records feeds back into the run.
type Recorder struct {
	byKind map[sim.EventKind][]time.Duration
	first  time.Time
	last   time.Time
}

// Wrap times every call to h and returns the timed handler and the recorder that holds the timings.
func Wrap(h sim.Handler) (sim.Handler, *Recorder) {
	r := &Recorder{byKind: map[sim.EventKind][]time.Duration{}}
	timed := func(s *sim.Sim, ev sim.Event) error {
		start := time.Now()
		if r.first.IsZero() {
			r.first = start
		}
		err := h(s, ev)
		r.last = time.Now()
		r.byKind[ev.Kind] = append(r.byKind[ev.Kind], r.last.Sub(start))
		return err
	}
	return timed, r
}

// Latency summarizes how long one kind of event took, in microseconds.
type Latency struct {
	Count  int     `json:"count"`
	MeanUS float64 `json:"mean_us"`
	P50US  float64 `json:"p50_us"`
	P95US  float64 `json:"p95_us"`
	P99US  float64 `json:"p99_us"`
	MaxUS  float64 `json:"max_us"`
}

// Summary is the metrics file written for one run.
type Summary struct {
	Events       int                `json:"events"`
	WallSeconds  float64            `json:"wall_seconds"`
	EventsPerSec float64            `json:"events_per_sec"`
	SimTimeUS    int64              `json:"sim_time_us"`
	ByKind       map[string]Latency `json:"by_kind"`
	Driver       lockstep.Stats     `json:"driver"`
}

// Summary turns the recorded timings into a Summary. The caller adds the sim time and driver stats.
func (r *Recorder) Summary() Summary {
	s := Summary{ByKind: map[string]Latency{}}
	for kind, ds := range r.byKind {
		s.Events += len(ds)
		s.ByKind[kind.String()] = summarize(ds)
	}
	if s.Events > 0 {
		s.WallSeconds = r.last.Sub(r.first).Seconds()
		if s.WallSeconds > 0 {
			s.EventsPerSec = float64(s.Events) / s.WallSeconds
		}
	}
	return s
}

// summarize computes count, mean, percentiles and max for one list of durations.
func summarize(ds []time.Duration) Latency {
	if len(ds) == 0 {
		return Latency{}
	}
	sorted := append([]time.Duration(nil), ds...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	var total time.Duration
	for _, d := range sorted {
		total += d
	}
	us := func(d time.Duration) float64 { return float64(d) / float64(time.Microsecond) }
	pct := func(p float64) float64 { return us(sorted[int(p*float64(len(sorted)-1))]) }
	return Latency{
		Count:  len(sorted),
		MeanUS: us(total) / float64(len(sorted)),
		P50US:  pct(0.50),
		P95US:  pct(0.95),
		P99US:  pct(0.99),
		MaxUS:  us(sorted[len(sorted)-1]),
	}
}

// WriteJSON saves a summary as indented JSON, creating the folder if needed.
func WriteJSON(path string, s Summary) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}
