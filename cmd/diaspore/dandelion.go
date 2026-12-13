package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"time"

	"github.com/ru-dr/diaspore/internal/config"
	"github.com/ru-dr/diaspore/internal/dandelion"
	"github.com/ru-dr/diaspore/internal/metrics"
	"github.com/ru-dr/diaspore/internal/pappus"
)

// Exit codes for dandelion and replay, the same as diaspore run: 0 nothing failed, 1 a seed failed, 2 trouble.
const (
	exitPass  = 0
	exitFail  = 1
	exitUsage = 2
)

// listed is how many failing seeds a sweep prints. Every one has its .pappus in the output folder.
const listed = 10

// dandelionCmd is "diaspore dandelion": it sweeps a range of seeds on the cores of this machine and writes a
// .pappus for every seed that fails, and sweep.json with the sweep's metrics (CP19, CP20).
func dandelionCmd(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("dandelion", flag.ContinueOnError)
	fs.SetOutput(stderr)
	seedsFlag := fs.String("seeds", "", "seeds to run, such as 1-500 (required)")
	cfgPath := fs.String("config", "diaspore.yaml", "config file")
	workers := fs.Int("workers", runtime.NumCPU(), "seeds to run at once")
	outDir := fs.String("out", "", `output folder for .pappus files and sweep.json (default "runs/dandelion-<seeds>")`)
	first := fs.Bool("first", false, "stop at the first failing seed")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitPass
		}
		return exitUsage
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "diaspore dandelion: unexpected argument %q\n", fs.Arg(0))
		return exitUsage
	}
	if *seedsFlag == "" {
		fmt.Fprintln(stderr, "diaspore dandelion: -seeds is required, such as -seeds 1-500")
		return exitUsage
	}
	r, err := dandelion.ParseRange(*seedsFlag)
	if err != nil {
		fmt.Fprintln(stderr, "diaspore dandelion:", err)
		return exitUsage
	}
	if *workers < 1 {
		fmt.Fprintln(stderr, "diaspore dandelion: -workers must be at least 1")
		return exitUsage
	}
	if *outDir == "" {
		*outDir = filepath.Join("runs", "dandelion-"+r.String())
	}
	cfg, err := config.Load(*cfgPath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitUsage
	}
	// Hashing the programs up front catches a missing floret before every seed fails on it.
	if _, err := pappus.Programs(cfg); err != nil {
		fmt.Fprintln(stderr, "diaspore dandelion:", err)
		return exitUsage
	}
	wd, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(stderr, "diaspore dandelion:", err)
		return exitUsage
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	fmt.Fprintf(stdout, "dandelion: seeds %s on %d workers\n", r, *workers)
	res, err := dandelion.Sweep(ctx, cfg, r, dandelion.Options{Workers: *workers, First: *first})
	if err != nil {
		fmt.Fprintln(stderr, "diaspore dandelion:", err)
		return exitUsage
	}
	sum := res.Metrics.Summary()
	if err := writeFound(cfg, wd, *outDir, res.Failed); err != nil {
		fmt.Fprintln(stderr, "diaspore dandelion:", err)
		return exitUsage
	}
	if err := metrics.WriteJSON(filepath.Join(*outDir, "sweep.json"), sum); err != nil {
		fmt.Fprintln(stderr, "diaspore dandelion:", err)
		return exitUsage
	}
	report(stdout, r, res.Ran, res.Failed, sum, *outDir)
	if ctx.Err() != nil {
		fmt.Fprintln(stderr, "diaspore dandelion: interrupted")
	}
	if len(res.Failed) > 0 {
		return exitFail
	}
	return exitPass
}

// writeFound writes one .pappus per failing seed into dir.
func writeFound(cfg *config.Config, wd, dir string, found []dandelion.Found) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, f := range found {
		p, err := pappus.New(version, cfg, f.Seed, wd, f.TraceHash, f.Failure)
		if err != nil {
			return err
		}
		if err := p.Write(filepath.Join(dir, pappus.Name(f.Seed))); err != nil {
			return err
		}
	}
	return nil
}

// report prints the sweep's numbers and its first few failing seeds.
func report(w io.Writer, r dandelion.Range, ran uint64, found []dandelion.Found, sum metrics.SweepSummary, dir string) {
	wall := time.Duration(sum.WallSeconds * float64(time.Second)).Round(time.Millisecond)
	fmt.Fprintf(w, "ran %d of %d seeds in %s: %.1f seeds/s, %d failed\n", ran, r.Len(), wall, sum.SeedsPerSec, len(found))
	for i, f := range found {
		if i == listed {
			fmt.Fprintf(w, "  ... and %d more\n", len(found)-listed)
			break
		}
		fmt.Fprintf(w, "  seed %d: %s: %s\n", f.Seed, f.Failure.Checker, f.Failure.Reason)
	}
	if len(found) > 0 {
		fmt.Fprintf(w, "replay one with: diaspore replay %s\n", filepath.Join(dir, pappus.Name(found[0].Seed)))
	}
	fmt.Fprintf(w, "metrics: %s\n", filepath.Join(dir, "sweep.json"))
}
