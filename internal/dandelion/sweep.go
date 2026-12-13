// Package dandelion sweeps many seeds and reports the ones that fail: on the cores of one machine (CP19, CP20,
// ADR 0028, ADR 0029), and across machines through a coordinator and its workers (CP24, ADR 0030).
// Each run stays single-threaded; parallelism lives only between seeds.
package dandelion

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ru-dr/diaspore/internal/config"
	"github.com/ru-dr/diaspore/internal/metrics"
	"github.com/ru-dr/diaspore/internal/pappus"
	"github.com/ru-dr/diaspore/internal/run"
)

// Range is the seeds From to To, both included.
type Range struct {
	From, To uint64
}

// Len is how many seeds the range holds.
func (r Range) Len() uint64 { return r.To - r.From + 1 }

func (r Range) String() string {
	if r.From == r.To {
		return strconv.FormatUint(r.From, 10)
	}
	return fmt.Sprintf("%d-%d", r.From, r.To)
}

// ParseRange reads "from-to", such as 1-500, or one seed.
func ParseRange(s string) (Range, error) {
	lo, hi, isRange := strings.Cut(s, "-")
	from, err := strconv.ParseUint(lo, 10, 64)
	if err != nil {
		return Range{}, fmt.Errorf("seeds %q: write a range like 1-500, of whole numbers from 0 to 2^64-1", s)
	}
	to := from
	if isRange {
		if to, err = strconv.ParseUint(hi, 10, 64); err != nil {
			return Range{}, fmt.Errorf("seeds %q: write a range like 1-500, of whole numbers from 0 to 2^64-1", s)
		}
	}
	if to < from {
		return Range{}, fmt.Errorf("seeds %q runs backwards; write the smaller seed first", s)
	}
	if from == 0 && to == math.MaxUint64 {
		return Range{}, fmt.Errorf("seeds %q: that is every seed; pick a smaller range", s)
	}
	return Range{from, to}, nil
}

// Found is one failing seed.
type Found struct {
	Seed      uint64
	TraceHash string
	Failure   pappus.Failure
}

// Outcome is how one seed ended, as a sweep reports it.
type Outcome struct {
	Found     *Found // nil when the seed passed
	TraceHash string // every seed's, so sweeps at different worker counts can be compared seed by seed
	Stat      metrics.SeedStat
}

// Seed runs one seed, timed, and says whether it failed. worker names who ran it, for the metrics.
// An error from the run itself, such as a floret that crashed on its own or hung, counts as a failure:
// the .pappus replays it like any other (ADR 0028).
func Seed(cfg *config.Config, s uint64, worker string) Outcome {
	wrap, rec := metrics.Hook()
	start := time.Now()
	res, err := run.Seed(cfg, s, run.Options{Wrap: wrap})
	st := metrics.SeedStat{
		Seed: s, Worker: worker, Start: start, Wall: time.Since(start),
		Events: res.Sim.Steps, FloretWait: rec.Busy(),
	}
	// Failed is the checkers' verdict, res.Failed(), or a run that errored before its checkers could run.
	// Counting both keeps the metrics' failed seeds the same list as the .pappus files.
	f, failed := pappus.Describe(res, err)
	st.Failed = res.Failed() || err != nil
	out := Outcome{Stat: st, TraceHash: res.TraceHash}
	if failed {
		out.Found = &Found{Seed: s, TraceHash: res.TraceHash, Failure: f}
	}
	return out
}

// Options shape a sweep on one machine.
type Options struct {
	Workers int    // goroutines running seeds at once; at least 1
	First   bool   // stop handing out seeds once one fails
	Prefix  string // put before each worker's name in the metrics, such as "host-b/"
	// OnSeed, when set, is called once per finished seed, from the worker that ran it.
	OnSeed func(Outcome)
}

// Result is a finished sweep.
type Result struct {
	Ran     uint64  // seeds that ran; less than the range only when First stopped the sweep, or ctx was cancelled
	Failed  []Found // sorted by seed, so the result does not depend on the number of workers
	Metrics *metrics.Sweep
}

// Sweep runs every seed in r on opt.Workers goroutines. Workers take the next seed from a shared counter, so
// a slow seed never holds up the others. Cancelling ctx stops handing out seeds; seeds already running finish.
func Sweep(ctx context.Context, cfg *config.Config, r Range, opt Options) (Result, error) {
	if opt.Workers < 1 {
		return Result{}, errors.New("dandelion: workers must be at least 1")
	}
	ctx, stop := context.WithCancel(ctx)
	defer stop()

	var mu sync.Mutex
	next, done := r.From, false
	take := func() (uint64, bool) {
		mu.Lock()
		defer mu.Unlock()
		if done || ctx.Err() != nil {
			return 0, false
		}
		s := next
		if s == r.To {
			done = true
		} else {
			next++
		}
		return s, true
	}

	res := Result{Metrics: metrics.NewSweep()}
	var ran uint64
	var wg sync.WaitGroup
	for w := 1; w <= opt.Workers; w++ {
		wg.Add(1)
		go func(name string) {
			defer wg.Done()
			for {
				s, ok := take()
				if !ok {
					return
				}
				out := Seed(cfg, s, name)
				res.Metrics.Add(out.Stat)
				mu.Lock()
				ran++
				if out.Found != nil {
					res.Failed = append(res.Failed, *out.Found)
					if opt.First {
						stop()
					}
				}
				mu.Unlock()
				if opt.OnSeed != nil {
					opt.OnSeed(out)
				}
			}
		}(fmt.Sprintf("%sw%d", opt.Prefix, w))
	}
	wg.Wait()
	res.Ran = ran
	sort.Slice(res.Failed, func(i, j int) bool { return res.Failed[i].Seed < res.Failed[j].Seed })
	return res, nil
}
