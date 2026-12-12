package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"

	"github.com/ru-dr/diaspore/internal/check"
	"github.com/ru-dr/diaspore/internal/config"
	"github.com/ru-dr/diaspore/internal/run"
	"github.com/ru-dr/diaspore/internal/trace"
)

// runCmd is "diaspore run": it reads everything about the run from the config and writes
// trace.jsonl, one stderr file per floret, and history.jsonl when there is a workload into the output folder.
func runCmd(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.SetOutput(stderr)
	seedFlag := fs.String("seed", "", "master seed, a whole number from 0 to 2^64-1 (required)")
	cfgPath := fs.String("config", "diaspore.yaml", "config file")
	outDir := fs.String("out", "", `output folder (default "runs/seed-<seed>")`)
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "diaspore run: unexpected argument %q\n", fs.Arg(0))
		return 2
	}
	if *seedFlag == "" {
		fmt.Fprintln(stderr, "diaspore run: -seed is required")
		return 2
	}
	s, err := strconv.ParseUint(*seedFlag, 10, 64)
	if err != nil {
		fmt.Fprintf(stderr, "diaspore run: -seed %q is not a whole number from 0 to 2^64-1\n", *seedFlag)
		return 2
	}
	if *outDir == "" {
		*outDir = filepath.Join("runs", fmt.Sprintf("seed-%d", s))
	}

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	res, err := execute(cfg, s, *outDir)
	if err != nil {
		fmt.Fprintf(stderr, "diaspore run: seed %d: %v\n", s, err)
		if res.TraceHash != "" {
			fmt.Fprintf(stderr, "trace so far: %s (sha256 %s)\n", filepath.Join(*outDir, "trace.jsonl"), res.TraceHash)
		}
		return 1
	}
	fmt.Fprintf(stdout, "seed %d: %s at %d us after %d steps\n", s, res.Sim.Reason, res.Sim.Time, res.Sim.Steps)
	fmt.Fprintf(stdout, "trace: %s\nsha256: %s\n", filepath.Join(*outDir, "trace.jsonl"), res.TraceHash)
	printChecks(stdout, res.Checks)
	if res.Failed() {
		return 1
	}
	return 0
}

// maxShown is how many violations a failed checker prints. Every one is in the history, so the rest can be found there.
const maxShown = 5

// printChecks writes one line per checker, and for a failed one its first few violations.
func printChecks(w io.Writer, checks []check.Result) {
	for _, c := range checks {
		if c.Passed() {
			fmt.Fprintf(w, "%s: pass\n", c.Checker)
			continue
		}
		fmt.Fprintf(w, "%s: FAIL, %d violations\n", c.Checker, len(c.Violations))
		for i, v := range c.Violations {
			if i == maxShown {
				fmt.Fprintf(w, "  ... and %d more\n", len(c.Violations)-maxShown)
				break
			}
			fmt.Fprintf(w, "  %s\n", v)
		}
	}
}

// execute runs the seed with its outputs in dir, closing every file it opened.
func execute(cfg *config.Config, s uint64, dir string) (run.Result, error) {
	errDir := filepath.Join(dir, "stderr")
	if err := os.MkdirAll(errDir, 0o755); err != nil {
		return run.Result{}, err
	}
	tw, err := trace.Create(filepath.Join(dir, "trace.jsonl"))
	if err != nil {
		return run.Result{}, err
	}
	files := map[string]*os.File{}
	var openErr error
	stderrFor := func(node string) io.Writer {
		if f, ok := files[node]; ok {
			return f
		}
		f, err := os.Create(filepath.Join(errDir, node+".log"))
		if err != nil {
			if openErr == nil {
				openErr = err
			}
			return io.Discard
		}
		files[node] = f
		return f
	}

	opt := run.Options{Trace: tw, Stderr: stderrFor}
	var hist *os.File
	if cfg.Workload != nil {
		if hist, err = os.Create(filepath.Join(dir, "history.jsonl")); err != nil {
			tw.Close()
			return run.Result{}, err
		}
		opt.History = hist
	}

	res, runErr := run.Seed(cfg, s, opt)
	errs := []error{runErr, tw.Close(), openErr}
	if hist != nil {
		errs = append(errs, hist.Close())
	}
	for _, f := range files {
		errs = append(errs, f.Close())
	}
	return res, errors.Join(errs...)
}
