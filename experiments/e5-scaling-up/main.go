// E5: scaling up. Seeds per second against worker count on one machine, measured with the CP25b sweep metrics.
// -engine dandelion runs the CP20 dandelion.Sweep; -engine standin runs the stand-in that came before it:
// N goroutines pull seeds from a channel and call run.Seed, one seed each.
// Either way it checks that every seed gives the same trace hash at every worker count.
// Run from the repo root: go run ./experiments/e5-scaling-up
package main

import (
	"context"
	"encoding/csv"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ru-dr/diaspore/internal/config"
	"github.com/ru-dr/diaspore/internal/dandelion"
	"github.com/ru-dr/diaspore/internal/metrics"
	"github.com/ru-dr/diaspore/internal/run"
)

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "e5:", err)
		os.Exit(1)
	}
}

// ringConfig builds testdata/ring into dir and writes a diaspore.yaml for it there.
func ringConfig(dir string, nodes, hops int) *config.Config {
	bin := filepath.Join(dir, "ring")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	build := exec.Command("go", "build", "-o", bin, "./testdata/ring")
	build.Stderr = os.Stderr
	must(build.Run())
	yaml := fmt.Sprintf("version: 1\nnodes:\n  count: %d\n  command: ['%s', -hops, '%d']\nnetwork:\n  delay: 1ms-20ms\nrun:\n  duration: 60s\n", nodes, bin, hops)
	path := filepath.Join(dir, "diaspore.yaml")
	must(os.WriteFile(path, []byte(yaml), 0o644))
	cfg, err := config.Load(path)
	must(err)
	return cfg
}

// standin runs seeds 1 to n on the given number of workers. Each seed's hash is checked against hashes, which the
// first sweep fills in, and the number that differ is returned.
func standin(cfg *config.Config, workers, n int, hashes map[uint64]string) (metrics.SweepSummary, int) {
	rec := metrics.NewSweep()
	work := make(chan uint64)
	var mu sync.Mutex
	mismatches := 0
	var wg sync.WaitGroup
	for w := 1; w <= workers; w++ {
		wg.Add(1)
		go func(name string) {
			defer wg.Done()
			for s := range work {
				wrap, timing := metrics.Hook()
				start := time.Now()
				res, err := run.Seed(cfg, s, run.Options{Wrap: wrap})
				rec.Add(metrics.SeedStat{Seed: s, Worker: name, Start: start, Wall: time.Since(start),
					Events: res.Sim.Steps, FloretWait: timing.Busy(), Failed: err != nil})
				if err != nil {
					fmt.Fprintf(os.Stderr, "e5: seed %d: %v\n", s, err)
				}
				mu.Lock()
				if want, ok := hashes[s]; !ok {
					hashes[s] = res.TraceHash
				} else if want != res.TraceHash {
					mismatches++
				}
				mu.Unlock()
			}
		}(fmt.Sprintf("w%d", w))
	}
	for s := 1; s <= n; s++ {
		work <- uint64(s)
	}
	close(work)
	wg.Wait()
	return rec.Summary(), mismatches
}

// viaDandelion runs seeds 1 to n with the CP20 dandelion and checks each seed's hash the same way as standin.
func viaDandelion(cfg *config.Config, workers, n int, hashes map[uint64]string) (metrics.SweepSummary, int) {
	var mu sync.Mutex
	mismatches := 0
	res, err := dandelion.Sweep(context.Background(), cfg, dandelion.Range{From: 1, To: uint64(n)}, dandelion.Options{
		Workers: workers,
		OnSeed: func(o dandelion.Outcome) {
			mu.Lock()
			defer mu.Unlock()
			if want, ok := hashes[o.Stat.Seed]; !ok {
				hashes[o.Stat.Seed] = o.TraceHash
			} else if want != o.TraceHash {
				mismatches++
			}
		},
	})
	must(err)
	for _, f := range res.Failed {
		fmt.Fprintf(os.Stderr, "e5: seed %d: %s\n", f.Seed, f.Failure.Reason)
	}
	return res.Metrics.Summary(), mismatches
}

func main() {
	workerList := flag.String("workers", "1,2,4,8", "comma-separated worker counts")
	seeds := flag.Int("seeds", 500, "seeds per sweep, 1 to n")
	repeats := flag.Int("repeats", 3, "sweeps per worker count")
	nodes := flag.Int("nodes", 3, "florets per run")
	hops := flag.Int("hops", 200, "hops per run")
	outCSV := flag.String("out", "experiments/e5-scaling-up/results/results.csv", "CSV file for the results")
	runsDir := flag.String("runs", "experiments/e5-scaling-up/results/sweeps", "folder for each sweep's summary JSON")
	engine := flag.String("engine", "dandelion", "dandelion (the CP20 sweep) or standin (the channel stand-in E2 first ran)")
	flag.Parse()
	sweep := viaDandelion
	switch *engine {
	case "dandelion":
	case "standin":
		sweep = standin
	default:
		must(fmt.Errorf("-engine %q: want dandelion or standin", *engine))
	}

	tmp, err := os.MkdirTemp("", "diaspore-e5")
	must(err)
	defer os.RemoveAll(tmp)
	cfg := ringConfig(tmp, *nodes, *hops)

	must(os.MkdirAll(filepath.Dir(*outCSV), 0o755))
	f, err := os.Create(*outCSV)
	must(err)
	defer f.Close()
	w := csv.NewWriter(f)
	must(w.Write([]string{"workers", "repeat", "seeds", "wall_s", "seeds_per_sec", "events_per_sec",
		"floret_wait_share", "seed_p50_ms", "seed_p99_ms", "min_utilization", "failed", "hash_mismatches"}))

	hashes := map[uint64]string{}
	for _, field := range strings.Split(*workerList, ",") {
		workers, err := strconv.Atoi(field)
		must(err)
		for rep := 1; rep <= *repeats; rep++ {
			sum, mismatches := sweep(cfg, workers, *seeds, hashes)
			must(metrics.WriteJSON(filepath.Join(*runsDir, fmt.Sprintf("w%02d-%d.json", workers, rep)), sum))
			minUtil := 1.0
			for _, ws := range sum.ByWorker {
				minUtil = min(minUtil, ws.Utilization)
			}
			must(w.Write([]string{strconv.Itoa(workers), strconv.Itoa(rep), strconv.Itoa(sum.Seeds),
				fmt.Sprintf("%.3f", sum.WallSeconds), fmt.Sprintf("%.1f", sum.SeedsPerSec), fmt.Sprintf("%.0f", sum.EventsPerSec),
				fmt.Sprintf("%.3f", sum.FloretWaitShare), fmt.Sprintf("%.2f", sum.SeedWall.P50US/1000),
				fmt.Sprintf("%.2f", sum.SeedWall.P99US/1000), fmt.Sprintf("%.3f", minUtil),
				strconv.Itoa(len(sum.FailedSeeds)), strconv.Itoa(mismatches)}))
			w.Flush()
			fmt.Printf("workers=%2d rep=%d  %7.1f seeds/s  seed p50 %6.2f ms  p99 %6.2f ms  floret wait %4.1f%%  min util %4.2f  hash mismatches %d\n",
				workers, rep, sum.SeedsPerSec, sum.SeedWall.P50US/1000, sum.SeedWall.P99US/1000, 100*sum.FloretWaitShare, minUtil, mismatches)
		}
	}
	must(w.Error())
}
