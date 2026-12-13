package dandelion

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"sync"
	"time"

	"github.com/ru-dr/diaspore/internal/metrics"
	"github.com/ru-dr/diaspore/internal/pappus"
)

// Coordinator hands out ranges of seeds to workers on any machine, collects what they find, and gives a range
// whose lease expires to another worker (CP24, ADR 0030). It runs no seeds itself.
//
// Ranges are small and handed out one at a time as workers ask, so a slow seed holds up only its own range,
// and a fast worker simply asks more often. Re-running a seed is safe: the same seed always gives the same run.
type Coordinator struct {
	job  Job
	size uint64 // seeds per range

	mu       sync.Mutex
	now      func() time.Time
	next     uint64  // first seed not yet handed out for the first time
	handed   bool    // the last seed has been handed out once
	retry    []Range // ranges whose lease expired, handed out again before new ones
	leases   map[uint64]*lease
	lastID   uint64
	done     map[uint64]string // seed to trace hash, once reported
	found    map[uint64]Found
	stats    *metrics.Sweep
	first    time.Time // the first lease handed out
	last     time.Time // the last new seed reported
	finished chan struct{}

	reassigned int             // leases that expired and went back out
	duplicates int             // seeds reported again after their lease expired
	mismatches []uint64        // seeds two workers reported with different trace hashes
	handling   []time.Duration // time the coordinator spent on each lease request
	rtt        []time.Duration // time each worker waited for a lease, as the worker saw it
	byWorker   map[string]int  // leases taken per worker
}

type lease struct {
	r        Range
	worker   string
	deadline time.Time
}

// NewCoordinator makes a coordinator for job, handing out size seeds at a time.
func NewCoordinator(job Job, size uint64) (*Coordinator, error) {
	if size < 1 {
		return nil, errors.New("dandelion: range size must be at least 1")
	}
	if job.Lease <= 0 {
		return nil, errors.New("dandelion: lease must be longer than 0")
	}
	return &Coordinator{
		job: job, size: size, now: time.Now, next: job.Seeds.From,
		leases: map[uint64]*lease{}, done: map[uint64]string{}, found: map[uint64]Found{},
		stats: metrics.NewSweep(), finished: make(chan struct{}), byWorker: map[string]int{},
	}, nil
}

// Finished is closed once every seed in the job has been reported.
func (c *Coordinator) Finished() <-chan struct{} { return c.finished }

// Handler serves the coordinator's four endpoints.
func (c *Coordinator) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+pathJob, func(w http.ResponseWriter, r *http.Request) { reply(w, c.job) })
	mux.HandleFunc("POST "+pathLease, func(w http.ResponseWriter, r *http.Request) {
		var req LeaseRequest
		if !decode(w, r, &req) {
			return
		}
		reply(w, c.lease(req.Worker))
	})
	mux.HandleFunc("POST "+pathHeartbeat, func(w http.ResponseWriter, r *http.Request) {
		var hb Heartbeat
		if !decode(w, r, &hb) {
			return
		}
		if !c.renew(hb.ID) {
			http.Error(w, "lease expired", http.StatusGone)
			return
		}
		reply(w, struct{}{})
	})
	mux.HandleFunc("POST "+pathReport, func(w http.ResponseWriter, r *http.Request) {
		var rep Report
		if !decode(w, r, &rep) {
			return
		}
		out, err := c.report(rep)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		reply(w, out)
	})
	return mux
}

// maxBody caps a request. A report of a 1,000-seed range is well under 1 MiB.
const maxBody = 8 << 20

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	if err := dec.Decode(v); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return false
	}
	return true
}

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

// lease hands out a range: one whose lease expired first, else the next new one.
func (c *Coordinator) lease(worker string) LeaseReply {
	c.mu.Lock()
	defer c.mu.Unlock()
	start := c.now()
	defer func() { c.handling = append(c.handling, c.now().Sub(start)) }()
	c.expire(start)
	if c.isDone() {
		return LeaseReply{Done: true}
	}
	var r Range
	switch {
	case len(c.retry) > 0:
		r, c.retry = c.retry[0], c.retry[1:]
	case !c.handed:
		r = Range{c.next, c.next + min(c.size-1, c.job.Seeds.To-c.next)}
		if r.To == c.job.Seeds.To {
			c.handed = true
		} else {
			c.next = r.To + 1
		}
	default:
		// Every range is out. Ask again after a fraction of a lease, when one may have expired.
		return LeaseReply{Wait: c.job.Lease / 4}
	}
	if c.first.IsZero() {
		c.first = start
	}
	c.lastID++
	c.leases[c.lastID] = &lease{r: r, worker: worker, deadline: start.Add(c.job.Lease)}
	c.byWorker[worker]++
	return LeaseReply{ID: c.lastID, Seeds: r}
}

// expire puts the seeds of every lease past its deadline back to be handed out again. Seeds already reported
// are left out, so a range shrinks to only what is still missing.
func (c *Coordinator) expire(now time.Time) {
	for id, l := range c.leases {
		if now.Before(l.deadline) {
			continue
		}
		delete(c.leases, id)
		c.reassigned++
		c.retry = append(c.retry, c.missing(l.r)...)
	}
}

// missing splits r into the runs of seeds not yet reported.
func (c *Coordinator) missing(r Range) []Range {
	var out []Range
	for s := r.From; ; s++ {
		if _, ok := c.done[s]; !ok {
			if n := len(out); n > 0 && out[n-1].To == s-1 {
				out[n-1].To = s
			} else {
				out = append(out, Range{s, s})
			}
		}
		if s == r.To {
			return out
		}
	}
}

func (c *Coordinator) renew(id uint64) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	c.expire(now)
	l, ok := c.leases[id]
	if !ok {
		return false
	}
	l.deadline = now.Add(c.job.Lease)
	return true
}

// report records a lease's seeds. The first report of a seed wins; a later one is a duplicate, and if its trace
// hash differs the seed is recorded as a mismatch, which means a floret or a machine is not deterministic.
func (c *Coordinator) report(rep Report) (ReportReply, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out ReportReply
	for _, sr := range rep.Seeds {
		if sr.Seed < c.job.Seeds.From || sr.Seed > c.job.Seeds.To {
			return out, fmt.Errorf("seed %d is outside the job's seeds %s", sr.Seed, c.job.Seeds)
		}
	}
	if l, ok := c.leases[rep.ID]; ok && l.worker == rep.Worker {
		delete(c.leases, rep.ID)
	}
	c.rtt = append(c.rtt, rep.LeaseRTT)
	for _, sr := range rep.Seeds {
		if prev, ok := c.done[sr.Seed]; ok {
			out.Duplicates++
			c.duplicates++
			if prev != sr.TraceHash {
				c.mismatches = append(c.mismatches, sr.Seed)
			}
			continue
		}
		out.Accepted++
		c.done[sr.Seed] = sr.TraceHash
		c.last = c.now()
		c.stats.Add(sr.Stat)
		if sr.Failure != nil {
			c.found[sr.Seed] = Found{Seed: sr.Seed, TraceHash: sr.TraceHash, Failure: *sr.Failure}
		}
	}
	if c.isDone() {
		select {
		case <-c.finished:
		default:
			close(c.finished)
		}
	}
	return out, nil
}

func (c *Coordinator) isDone() bool {
	return uint64(len(c.done)) == c.job.Seeds.Len()
}

// CoordinatorResult is a finished sweep across workers.
type CoordinatorResult struct {
	Failed  []Found // sorted by seed, each once
	Metrics *metrics.Sweep
	Summary CoordinatorSummary
}

// CoordinatorSummary is the coordinator's side of the sweep, written next to the merged SweepSummary.
// Its wall time is measured on the coordinator's clock alone, so the workers' clocks never need to agree.
type CoordinatorSummary struct {
	Seeds          uint64          `json:"seeds"`
	RangeSize      uint64          `json:"range_size"`
	WallSeconds    float64         `json:"wall_seconds"`  // first lease handed out to the last new seed reported
	SeedsPerSec    float64         `json:"seeds_per_sec"` // the CP24 scaling number
	Leases         int             `json:"leases"`
	Reassigned     int             `json:"reassigned"`      // leases that expired and went to another worker
	Duplicates     int             `json:"duplicates"`      // seeds reported twice; their first report counts
	HashMismatches []uint64        `json:"hash_mismatches"` // seeds two workers ran to different traces
	LeaseHandling  metrics.Latency `json:"lease_handling"`  // coordinator time per lease request, in microseconds
	LeaseRTT       metrics.Latency `json:"lease_rtt"`       // worker wait per lease, network included, in microseconds
	LeasesByWorker map[string]int  `json:"leases_by_worker"`
}

// Result gives what the sweep found so far; after Finished is closed it is the whole sweep.
func (c *Coordinator) Result() CoordinatorResult {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := CoordinatorResult{Metrics: c.stats}
	for _, f := range c.found {
		out.Failed = append(out.Failed, f)
	}
	sort.Slice(out.Failed, func(i, j int) bool { return out.Failed[i].Seed < out.Failed[j].Seed })
	leases := 0
	byWorker := map[string]int{}
	for w, n := range c.byWorker {
		leases += n
		byWorker[w] = n
	}
	s := CoordinatorSummary{
		Seeds: uint64(len(c.done)), RangeSize: c.size, Leases: leases, Reassigned: c.reassigned, Duplicates: c.duplicates,
		HashMismatches: append([]uint64{}, c.mismatches...), LeaseHandling: metrics.Summarize(c.handling),
		LeaseRTT: metrics.Summarize(c.rtt), LeasesByWorker: byWorker,
	}
	if !c.first.IsZero() && c.last.After(c.first) {
		s.WallSeconds = c.last.Sub(c.first).Seconds()
		s.SeedsPerSec = float64(s.Seeds) / s.WallSeconds
	}
	out.Summary = s
	return out
}

// Pappus turns a failing seed back into its .pappus, the same as a sweep on one machine writes.
func (f Found) Pappus(diaspore string, job Job, wd string) (*pappus.File, error) {
	return pappus.New(diaspore, job.Config, f.Seed, wd, f.TraceHash, f.Failure)
}
