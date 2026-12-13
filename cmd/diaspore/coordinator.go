package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"time"

	"github.com/ru-dr/diaspore/internal/config"
	"github.com/ru-dr/diaspore/internal/dandelion"
	"github.com/ru-dr/diaspore/internal/metrics"
	"github.com/ru-dr/diaspore/internal/pappus"
	"github.com/ru-dr/diaspore/internal/protocol"
)

// grace is how long a finished coordinator keeps answering, so every worker hears that the sweep is done.
const grace = 3 * time.Second

// coordinatorCmd is "diaspore coordinator": it hands out seed ranges to workers on any machine, collects their
// failures, and gives a dead worker's ranges to another (CP24, ADR 0030). It writes the same outputs as dandelion,
// plus coordinator.json with the cost of handing out work.
func coordinatorCmd(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("coordinator", flag.ContinueOnError)
	fs.SetOutput(stderr)
	seedsFlag := fs.String("seeds", "", "seeds to run, such as 1-5000 (required)")
	cfgPath := fs.String("config", "diaspore.yaml", "config file; every worker needs the same one")
	listen := fs.String("listen", ":7070", "address to listen on")
	size := fs.Uint64("range", 10, "seeds per range handed to a worker")
	leaseFor := fs.Duration("lease", 30*time.Second, "a range whose worker is silent this long goes to another worker")
	outDir := fs.String("out", "", `output folder (default "runs/coordinator-<seeds>")`)
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitPass
		}
		return exitUsage
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "diaspore coordinator: unexpected argument %q\n", fs.Arg(0))
		return exitUsage
	}
	if *seedsFlag == "" {
		fmt.Fprintln(stderr, "diaspore coordinator: -seeds is required, such as -seeds 1-5000")
		return exitUsage
	}
	r, err := dandelion.ParseRange(*seedsFlag)
	if err != nil {
		fmt.Fprintln(stderr, "diaspore coordinator:", err)
		return exitUsage
	}
	if *outDir == "" {
		*outDir = filepath.Join("runs", "coordinator-"+r.String())
	}
	cfg, err := config.Load(*cfgPath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitUsage
	}
	progs, err := pappus.Programs(cfg)
	if err != nil {
		fmt.Fprintln(stderr, "diaspore coordinator:", err)
		return exitUsage
	}
	wd, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(stderr, "diaspore coordinator:", err)
		return exitUsage
	}
	job := dandelion.Job{Diaspore: version, Protocol: protocol.Version, Config: cfg, Programs: progs, Seeds: r, Lease: *leaseFor}
	c, err := dandelion.NewCoordinator(job, *size)
	if err != nil {
		fmt.Fprintln(stderr, "diaspore coordinator:", err)
		return exitUsage
	}
	ln, err := net.Listen("tcp", *listen)
	if err != nil {
		fmt.Fprintln(stderr, "diaspore coordinator:", err)
		return exitUsage
	}
	srv := &http.Server{Handler: c.Handler(), ReadHeaderTimeout: 10 * time.Second}
	go srv.Serve(ln)

	fmt.Fprintf(stdout, "coordinator: seeds %s in ranges of %d, listening on %s\n", r, *size, ln.Addr())
	fmt.Fprintf(stdout, "start workers on each machine, from a checkout with the same florets built:\n")
	fmt.Fprintf(stdout, "  diaspore worker -coordinator http://<this-host>:%d -config %s\n", ln.Addr().(*net.TCPAddr).Port, *cfgPath)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	select {
	case <-c.Finished():
		time.Sleep(grace)
	case <-ctx.Done():
		fmt.Fprintln(stderr, "diaspore coordinator: interrupted; writing what was found so far")
	}
	shut, cancel := context.WithTimeout(context.Background(), time.Second)
	srv.Shutdown(shut)
	cancel()

	res := c.Result()
	sum := res.Metrics.Summary()
	if err := writeFound(cfg, wd, *outDir, res.Failed); err != nil {
		fmt.Fprintln(stderr, "diaspore coordinator:", err)
		return exitUsage
	}
	for name, v := range map[string]any{"sweep.json": sum, "coordinator.json": res.Summary} {
		if err := metrics.WriteJSON(filepath.Join(*outDir, name), v); err != nil {
			fmt.Fprintln(stderr, "diaspore coordinator:", err)
			return exitUsage
		}
	}
	// Seeds per second comes from the coordinator's clock: the workers' clocks need not agree.
	shown := sum
	shown.WallSeconds, shown.SeedsPerSec = res.Summary.WallSeconds, res.Summary.SeedsPerSec
	report(stdout, r, res.Summary.Seeds, res.Failed, shown, *outDir)
	s := res.Summary
	fmt.Fprintf(stdout, "%d leases to %d workers, %d reassigned, %d duplicate seeds; lease handling p50 %.0f us, worker wait p50 %.0f us\n",
		s.Leases, len(s.LeasesByWorker), s.Reassigned, s.Duplicates, s.LeaseHandling.P50US, s.LeaseRTT.P50US)
	if len(s.HashMismatches) > 0 {
		fmt.Fprintf(stdout, "NOT DETERMINISTIC: seeds %v gave different traces on different workers\n", s.HashMismatches)
	}
	if s.Seeds < r.Len() {
		fmt.Fprintf(stderr, "diaspore coordinator: only %d of %d seeds finished\n", s.Seeds, r.Len())
		return exitUsage
	}
	if len(res.Failed) > 0 {
		return exitFail
	}
	return exitPass
}

// workerCmd is "diaspore worker": it joins a coordinator's sweep and runs ranges until every seed is done.
func workerCmd(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("worker", flag.ContinueOnError)
	fs.SetOutput(stderr)
	url := fs.String("coordinator", "", "the coordinator's address, such as http://host-a:7070 (required)")
	cfgPath := fs.String("config", "diaspore.yaml", "config file; it must match the coordinator's")
	workers := fs.Int("workers", runtime.NumCPU(), "seeds to run at once on this machine")
	host, _ := os.Hostname()
	name := fs.String("name", host, "this machine's name in the metrics")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitPass
		}
		return exitUsage
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "diaspore worker: unexpected argument %q\n", fs.Arg(0))
		return exitUsage
	}
	if *url == "" {
		fmt.Fprintln(stderr, "diaspore worker: -coordinator is required, such as -coordinator http://host-a:7070")
		return exitUsage
	}
	if *workers < 1 {
		fmt.Fprintln(stderr, "diaspore worker: -workers must be at least 1")
		return exitUsage
	}
	cfg, err := config.Load(*cfgPath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitUsage
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	fmt.Fprintf(stdout, "worker %s: %d workers, joining %s\n", *name, *workers, *url)
	err = dandelion.Work(ctx, dandelion.WorkerOptions{URL: *url, Config: cfg, Diaspore: version, Workers: *workers, Name: *name})
	switch {
	case errors.Is(err, context.Canceled):
		fmt.Fprintln(stderr, "diaspore worker: stopped; the coordinator gives unfinished ranges to another worker")
		return exitFail
	case err != nil:
		fmt.Fprintln(stderr, "diaspore worker:", err)
		return exitUsage
	}
	fmt.Fprintln(stdout, "worker: the sweep is done")
	return exitPass
}
