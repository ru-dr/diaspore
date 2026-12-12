package metrics

import (
	"sort"
	"sync"
	"time"
)

// SeedStat is one seed as a sweep sees it (CP25b, ADR 0027). Whatever runs seeds, the CP20 dandelion, a CP24
// worker, or the E5 stand-in, adds one per seed. Times are real time, never part of the run.
type SeedStat struct {
	Seed       uint64
	Worker     string        // who ran it, such as "w3", or "host-b/w1" across machines
	Start      time.Time     // when the seed started
	Wall       time.Duration // how long the whole seed took, process starts included
	Events     int           // events the run handled
	FloretWait time.Duration // time inside the lockstep handler, nearly all of it a round trip to a floret (ADR 0015)
	Failed     bool          // the run failed or a checker broke
}

// Sweep collects SeedStats from many workers at once. Add is safe to call from any goroutine.
type Sweep struct {
	mu    sync.Mutex
	seeds []SeedStat
}

func NewSweep() *Sweep {
	return &Sweep{}
}

func (s *Sweep) Add(st SeedStat) {
	s.mu.Lock()
	s.seeds = append(s.seeds, st)
	s.mu.Unlock()
}

// WorkerStat is one worker's share of a sweep.
type WorkerStat struct {
	Seeds       int     `json:"seeds"`
	BusySeconds float64 `json:"busy_seconds"` // sum of its seeds' wall times
	Utilization float64 `json:"utilization"`  // busy time over the sweep's wall time; 1 means never idle
}

// SweepSummary is the metrics file written for one sweep.
type SweepSummary struct {
	Seeds           int                   `json:"seeds"`
	Workers         int                   `json:"workers"`
	WallSeconds     float64               `json:"wall_seconds"`      // first seed's start to last seed's end
	SeedsPerSec     float64               `json:"seeds_per_sec"`     // the CP20 and CP24 scaling number
	EventsPerSec    float64               `json:"events_per_sec"`    // within one run: all events over all seed time
	FloretWaitShare float64               `json:"floret_wait_share"` // share of seed time spent in the handler
	SeedWall        Latency               `json:"seed_wall"`         // per-seed wall time, in microseconds
	FailedSeeds     []uint64              `json:"failed_seeds"`      // sorted, so two sweeps compare directly
	ByWorker        map[string]WorkerStat `json:"by_worker"`
}

// Summary turns the collected seeds into a SweepSummary. The order seeds were added in does not matter.
func (s *Sweep) Summary() SweepSummary {
	s.mu.Lock()
	seeds := append([]SeedStat(nil), s.seeds...)
	s.mu.Unlock()

	out := SweepSummary{Seeds: len(seeds), FailedSeeds: []uint64{}, ByWorker: map[string]WorkerStat{}}
	if len(seeds) == 0 {
		return out
	}
	first, last := seeds[0].Start, seeds[0].Start.Add(seeds[0].Wall)
	var walls []time.Duration
	var busy, wait time.Duration
	events := 0
	for _, st := range seeds {
		if st.Start.Before(first) {
			first = st.Start
		}
		if end := st.Start.Add(st.Wall); end.After(last) {
			last = end
		}
		walls = append(walls, st.Wall)
		busy += st.Wall
		wait += st.FloretWait
		events += st.Events
		if st.Failed {
			out.FailedSeeds = append(out.FailedSeeds, st.Seed)
		}
		w := out.ByWorker[st.Worker]
		w.Seeds++
		w.BusySeconds += st.Wall.Seconds()
		out.ByWorker[st.Worker] = w
	}
	sort.Slice(out.FailedSeeds, func(i, j int) bool { return out.FailedSeeds[i] < out.FailedSeeds[j] })
	out.Workers = len(out.ByWorker)
	out.WallSeconds = last.Sub(first).Seconds()
	out.SeedWall = summarize(walls)
	if out.WallSeconds > 0 {
		out.SeedsPerSec = float64(len(seeds)) / out.WallSeconds
		for name, w := range out.ByWorker {
			w.Utilization = w.BusySeconds / out.WallSeconds
			out.ByWorker[name] = w
		}
	}
	if busy > 0 {
		out.EventsPerSec = float64(events) / busy.Seconds()
		out.FloretWaitShare = float64(wait) / float64(busy)
	}
	return out
}
