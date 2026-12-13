// E1: find and replay. Sweeps examples/kv with each planted bug (and the correct floret as a control) under fault
// mixes from light to heavy, with both checkers on. For every seed it records whether it failed and how many
// violations each checker found; for every failing seed it writes a .pappus, which replay.sh then replays with the
// real `diaspore replay` to get the hash-match rate.
// Run from the repo root: go run ./experiments/e1-find-and-replay
package main

import (
	"encoding/csv"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ru-dr/diaspore/internal/config"
	"github.com/ru-dr/diaspore/internal/pappus"
	"github.com/ru-dr/diaspore/internal/run"
)

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "e1:", err)
		os.Exit(1)
	}
}

// Fault rules, as diaspore.yaml lines under faults:.
const (
	slow  = "  - fault: delay\n    chance: 0.1\n    amount: 50ms-150ms\n"
	drop  = "  - fault: drop\n    chance: 0.05\n"
	dup   = "  - fault: duplicate\n    chance: 0.05\n"
	crash = "  - fault: crash\n    every: 1s-4s\n    restart_after: 100ms-1s\n    nodes: [n1]\n"
)

// mixes go from light to heavy. Every mix keeps the base delay of 1ms-20ms.
var mixes = []struct{ name, faults string }{
	{"base", ""},
	{"slow", slow},
	{"slow+drop", slow + drop},
	{"slow+drop+dup", slow + drop + dup},
	{"crash", crash},
	{"all", slow + drop + dup + crash},
}

var bugs = []string{"flush", "stale-reads", "none"}

func writeConfig(dir, bug, faults string) *config.Config {
	y := "version: 1\nnodes:\n  count: 3\n  command: [./kvnode, -bug, " + bug + "]\nnetwork:\n  delay: 1ms-20ms\n" +
		"workload:\n  type: kv\n  clients: 3\n  ops: 200\n"
	if faults != "" {
		y += "faults:\n" + faults
	}
	y += "checkers:\n  - acked-writes\n  - linearizability\nrun:\n  duration: 60s\n"
	path := filepath.Join(dir, "diaspore.yaml")
	must(os.WriteFile(path, []byte(y), 0o644))
	cfg, err := config.Load(path)
	must(err)
	return cfg
}

type row struct {
	seed               uint64
	failed             bool
	checker            string // first failing checker, or "run"
	at                 uint64
	acked, lin         int
	hash               string
	runErr             string
	ackedFail, linFail bool
}

func sweep(cfg *config.Config, n, workers int, pappusDir, wd string) []row {
	rows := make([]row, n)
	work := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range work {
				s := uint64(i + 1)
				res, err := run.Seed(cfg, s, run.Options{})
				r := row{seed: s, hash: res.TraceHash}
				if err != nil {
					r.runErr = err.Error()
				}
				for _, c := range res.Checks {
					switch c.Checker {
					case "acked-writes":
						r.acked, r.ackedFail = len(c.Violations), !c.Passed()
					case "linearizability":
						r.lin, r.linFail = len(c.Violations), !c.Passed()
					}
				}
				if f, bad := pappus.Describe(res, err); bad {
					r.failed, r.checker, r.at = true, f.Checker, f.Time
					p, perr := pappus.New("e1", cfg, s, wd, res.TraceHash, f)
					must(perr)
					must(p.Write(filepath.Join(pappusDir, pappus.Name(s))))
				}
				rows[i] = r
			}
		}()
	}
	for i := 0; i < n; i++ {
		work <- i
	}
	close(work)
	wg.Wait()
	return rows
}

func main() {
	seeds := flag.Int("seeds", 500, "seeds per sweep, 1 to n")
	workers := flag.Int("workers", 20, "seeds run at once")
	work := flag.String("work", filepath.Join(os.TempDir(), "diaspore-e1"), "folder for configs, the kvnode binary and .pappus files")
	out := flag.String("out", "experiments/e1-find-and-replay/results", "folder for the CSV files")
	flag.Parse()

	wd, err := os.Getwd()
	must(err)
	must(os.MkdirAll(*out, 0o755))
	bin := "kvnode"
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}

	perSeed, err := os.Create(filepath.Join(*out, "seeds.csv"))
	must(err)
	defer perSeed.Close()
	ps := csv.NewWriter(perSeed)
	must(ps.Write([]string{"bug", "mix", "seed", "failed", "checker", "fail_time_us", "acked_writes_violations",
		"linearizability_violations", "run_error", "trace_hash"}))

	summary, err := os.Create(filepath.Join(*out, "summary.csv"))
	must(err)
	defer summary.Close()
	sm := csv.NewWriter(summary)
	must(sm.Write([]string{"bug", "mix", "seeds", "failed", "fail_rate", "first_failing_seed", "acked_writes_failed",
		"linearizability_failed", "lin_only", "acked_only", "run_errors", "mean_acked_violations_per_failure",
		"median_acked_violations_per_failure", "max_acked_violations", "wall_seconds"}))

	for _, bug := range bugs {
		for _, m := range mixes {
			dir := filepath.Join(*work, bug+"_"+strings.ReplaceAll(m.name, "+", "-"))
			must(os.RemoveAll(dir))
			must(os.MkdirAll(filepath.Join(dir, "pappus"), 0o755))
			build := exec.Command("go", "build", "-o", filepath.Join(dir, bin), "./examples/kv")
			build.Stderr = os.Stderr
			must(build.Run())
			cfg := writeConfig(dir, bug, m.faults)

			start := time.Now()
			rows := sweep(cfg, *seeds, *workers, filepath.Join(dir, "pappus"), wd)
			wall := time.Since(start).Seconds()

			failed, aw, lin, linOnly, awOnly, runErrs := 0, 0, 0, 0, 0, 0
			first := ""
			var counts []int
			for _, r := range rows {
				must(ps.Write([]string{bug, m.name, strconv.FormatUint(r.seed, 10), strconv.FormatBool(r.failed), r.checker,
					strconv.FormatUint(r.at, 10), strconv.Itoa(r.acked), strconv.Itoa(r.lin), r.runErr, r.hash}))
				if !r.failed {
					continue
				}
				failed++
				if first == "" {
					first = strconv.FormatUint(r.seed, 10)
				}
				if r.runErr != "" {
					runErrs++
				}
				if r.ackedFail {
					aw++
					counts = append(counts, r.acked)
				}
				if r.linFail {
					lin++
				}
				if r.linFail && !r.ackedFail {
					linOnly++
				}
				if r.ackedFail && !r.linFail {
					awOnly++
				}
			}
			mean, med, max := "", "", ""
			if len(counts) > 0 {
				sort.Ints(counts)
				sum := 0
				for _, c := range counts {
					sum += c
				}
				mean = fmt.Sprintf("%.1f", float64(sum)/float64(len(counts)))
				med = strconv.Itoa(counts[len(counts)/2])
				max = strconv.Itoa(counts[len(counts)-1])
			}
			must(sm.Write([]string{bug, m.name, strconv.Itoa(*seeds), strconv.Itoa(failed),
				fmt.Sprintf("%.3f", float64(failed)/float64(*seeds)), first, strconv.Itoa(aw), strconv.Itoa(lin),
				strconv.Itoa(linOnly), strconv.Itoa(awOnly), strconv.Itoa(runErrs), mean, med, max, fmt.Sprintf("%.1f", wall)}))
			sm.Flush()
			ps.Flush()
			fmt.Printf("%-12s %-14s failed %3d/%d  first %-4s  acked-writes %3d  linearizability %3d  run errors %d  (%.0fs)\n",
				bug, m.name, failed, *seeds, first, aw, lin, runErrs, wall)
		}
	}
	must(ps.Error())
	must(sm.Error())
}
