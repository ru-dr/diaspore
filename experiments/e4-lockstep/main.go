// E4: the cost of lockstep on the real loop. Events per second as the number of florets grows, Go vs JavaScript.
// Run from the repo root: go run ./experiments/e4-lockstep
package main

import (
	"encoding/csv"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/ru-dr/diaspore/internal/capitulum"
	"github.com/ru-dr/diaspore/internal/floret"
	"github.com/ru-dr/diaspore/internal/lockstep"
	"github.com/ru-dr/diaspore/internal/metrics"
	"github.com/ru-dr/diaspore/internal/protocol"
	"github.com/ru-dr/diaspore/internal/seed"
	"github.com/ru-dr/diaspore/internal/sim"
)

// must stops the experiment on any setup error.
func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "e4:", err)
		os.Exit(1)
	}
}

// buildGoRing compiles the Go ring floret once and returns its path.
func buildGoRing(dir string) string {
	out := filepath.Join(dir, "ring")
	if runtime.GOOS == "windows" {
		out += ".exe"
	}
	build := exec.Command("go", "build", "-o", out, "./testdata/ring")
	build.Stderr = os.Stderr
	must(build.Run())
	return out
}

// names returns n01, n02, ... so the ring order is the same in Go and JavaScript.
func names(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("n%02d", i+1)
	}
	return out
}

// runOnce runs one ring of n florets for the given number of hops and returns its metrics.
func runOnce(command []string, n int) (metrics.Summary, error) {
	launch := func(name string) (capitulum.Node, error) {
		return floret.Start(floret.Config{Name: name, Command: command})
	}
	c, err := capitulum.New(names(n), launch, seed.NewSource(4217))
	if err != nil {
		return metrics.Summary{}, err
	}
	defer c.Close()

	d, err := lockstep.New(lockstep.Config{Capitulum: c, Route: lockstep.Fixed(100)})
	if err != nil {
		return metrics.Summary{}, err
	}
	handle, rec := metrics.Wrap(d.Handle)
	s := sim.New(protocol.MaxInt)
	for _, name := range c.Names() {
		if err := s.Schedule(sim.NewStart(0, name)); err != nil {
			return metrics.Summary{}, err
		}
	}
	res, err := s.Run(handle)
	if err != nil {
		return metrics.Summary{}, err
	}
	sum := rec.Summary()
	sum.SimTimeUS = int64(res.Time)
	sum.Driver = d.Stats
	return sum, nil
}

func main() {
	nodeList := flag.String("nodes", "2,4,8,16,32", "comma-separated floret counts")
	hops := flag.Int("hops", 20000, "hops the message makes around the ring")
	langs := flag.String("langs", "go,node", "floret languages to run: go, node")
	repeats := flag.Int("repeats", 3, "runs per configuration")
	outCSV := flag.String("out", "experiments/e4-lockstep/results/results.csv", "CSV file for the results")
	runsDir := flag.String("runs", "experiments/e4-lockstep/results/runs", "folder for each run's metrics JSON")
	flag.Parse()

	tmp, err := os.MkdirTemp("", "diaspore-e4")
	must(err)
	defer os.RemoveAll(tmp)
	goRing := buildGoRing(tmp)
	h := strconv.Itoa(*hops)
	commands := map[string][]string{
		"go":   {goRing, "-hops", h},
		"node": {"node", "experiments/e4-lockstep/ring.js", h},
	}

	must(os.MkdirAll(filepath.Dir(*outCSV), 0o755))
	f, err := os.Create(*outCSV)
	must(err)
	defer f.Close()
	w := csv.NewWriter(f)
	must(w.Write([]string{"lang", "nodes", "hops", "repeat", "events", "wall_s", "events_per_sec",
		"msg_mean_us", "msg_p50_us", "msg_p95_us", "msg_p99_us", "start_mean_ms", "dropped"}))

	for _, lang := range strings.Split(*langs, ",") {
		cmd, ok := commands[lang]
		if !ok {
			must(fmt.Errorf("unknown language %q", lang))
		}
		for _, field := range strings.Split(*nodeList, ",") {
			n, err := strconv.Atoi(field)
			must(err)
			for rep := 1; rep <= *repeats; rep++ {
				sum, err := runOnce(cmd, n)
				must(err)
				must(metrics.WriteJSON(filepath.Join(*runsDir, fmt.Sprintf("%s-%02d-%d.json", lang, n, rep)), sum))
				msg, start := sum.ByKind["message"], sum.ByKind["start"]
				row := []string{lang, strconv.Itoa(n), h, strconv.Itoa(rep), strconv.Itoa(sum.Events),
					fmt.Sprintf("%.3f", sum.WallSeconds), fmt.Sprintf("%.0f", sum.EventsPerSec),
					fmt.Sprintf("%.2f", msg.MeanUS), fmt.Sprintf("%.2f", msg.P50US), fmt.Sprintf("%.2f", msg.P95US),
					fmt.Sprintf("%.2f", msg.P99US), fmt.Sprintf("%.2f", start.MeanUS/1000), strconv.Itoa(sum.Driver.Dropped)}
				must(w.Write(row))
				w.Flush()
				fmt.Printf("%-4s nodes=%2d rep=%d  %8.0f events/s  message p50 %6.1f us  p99 %6.1f us  start %6.1f ms\n",
					lang, n, rep, sum.EventsPerSec, msg.P50US, msg.P99US, start.MeanUS/1000)
			}
		}
	}
	must(w.Error())
}
