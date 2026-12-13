package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/ru-dr/diaspore/internal/pappus"
	"github.com/ru-dr/diaspore/internal/protocol"
)

// replayCmd is "diaspore replay": it runs the seed a .pappus holds with the config it holds, writes the run's
// outputs, and checks that the trace hash matches (CP19, ADR 0028). Exit 0 means the same trace, so the failure
// came back; 1 means a different trace; 2 means trouble, such as a missing or unreadable file.
func replayCmd(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("replay", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", "", "folder the floret commands start in (default: the folder the .pappus records, from here)")
	outDir := fs.String("out", "", `output folder (default "runs/replay-seed-<seed>")`)
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitPass
		}
		return exitUsage
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(stderr, "usage: diaspore replay [-dir folder] [-out folder] <file.pappus>")
		return exitUsage
	}
	p, err := pappus.Read(fs.Arg(0))
	if err != nil {
		fmt.Fprintln(stderr, "diaspore replay:", err)
		return exitUsage
	}
	wd, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(stderr, "diaspore replay:", err)
		return exitUsage
	}
	cfg, err := p.Resolve(wd, *dir)
	if err != nil {
		fmt.Fprintln(stderr, "diaspore replay:", err)
		return exitUsage
	}
	if *outDir == "" {
		*outDir = filepath.Join("runs", fmt.Sprintf("replay-seed-%d", p.Seed))
	}

	// A changed program or version gets a warning, not a refusal: replaying a fixed floret to see the bug gone is a normal use.
	if p.Protocol != protocol.Version {
		fmt.Fprintf(stderr, "warning: the .pappus uses protocol v%d, this Diaspore speaks v%d\n", p.Protocol, protocol.Version)
	}
	if p.Diaspore != version {
		fmt.Fprintf(stderr, "warning: the .pappus was made by Diaspore %s, this is %s\n", p.Diaspore, version)
	}
	now, err := pappus.Programs(cfg)
	if err != nil {
		fmt.Fprintln(stderr, "diaspore replay:", err)
		fmt.Fprintln(stderr, "the floret commands start in", cfg.Dir, "; pass -dir to point at the folder with the florets")
		return exitUsage
	}
	for _, line := range p.Changed(now) {
		fmt.Fprintln(stderr, "warning: floret program", line)
	}

	fmt.Fprintf(stdout, "replay: seed %d, expecting %s: %s\n", p.Seed, p.Failure.Checker, p.Failure.Reason)
	res, runErr := execute(cfg, p.Seed, *outDir)
	if res.TraceHash == "" {
		fmt.Fprintln(stderr, "diaspore replay:", runErr)
		return exitUsage
	}
	if runErr != nil {
		fmt.Fprintf(stdout, "run failed: %v\n", runErr)
	} else {
		fmt.Fprintf(stdout, "seed %d: %s at %d us after %d steps\n", p.Seed, res.Sim.Reason, res.Sim.Time, res.Sim.Steps)
	}
	printChecks(stdout, res.Checks)
	fmt.Fprintf(stdout, "trace: %s\n", filepath.Join(*outDir, "trace.jsonl"))
	if res.TraceHash != p.TraceHash {
		fmt.Fprintf(stdout, "DIFFERENT trace: sha256 %s, the .pappus expects %s\n", res.TraceHash, p.TraceHash)
		return exitFail
	}
	fmt.Fprintf(stdout, "same trace: sha256 %s\n", res.TraceHash)
	return exitPass
}
