package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/ru-dr/diaspore/internal/config"
	"github.com/ru-dr/diaspore/internal/run"
	"github.com/ru-dr/diaspore/internal/trace"
)

// check-determinism exit codes follow diff and cmp, so a script can tell "differ" from "could not check" (ADR 0025).
const (
	exitSame    = 0
	exitDiffer  = 1
	exitTrouble = 2
)

// shown is how many bytes of a differing trace line are printed; the full lines stay in the kept files.
const shown = 400

// checkDeterminism is "diaspore check-determinism": it runs one seed twice and compares the two traces byte for byte (CP12).
func checkDeterminism(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("check-determinism", flag.ContinueOnError)
	fs.SetOutput(stderr)
	seedFlag := fs.String("seed", "", "master seed to run twice, a whole number from 0 to 2^64-1 (required)")
	cfgPath := fs.String("config", "diaspore.yaml", "config file")
	keep := fs.String("keep", "", "folder to keep both traces in (default: a temporary folder, kept only when they differ)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitSame
		}
		return exitTrouble
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "diaspore check-determinism: unexpected argument %q\n", fs.Arg(0))
		return exitTrouble
	}
	if *seedFlag == "" {
		fmt.Fprintln(stderr, "diaspore check-determinism: -seed is required")
		return exitTrouble
	}
	s, err := strconv.ParseUint(*seedFlag, 10, 64)
	if err != nil {
		fmt.Fprintf(stderr, "diaspore check-determinism: -seed %q is not a whole number from 0 to 2^64-1\n", *seedFlag)
		return exitTrouble
	}

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitTrouble
	}
	dir, temp := *keep, *keep == ""
	if temp {
		dir, err = os.MkdirTemp("", "diaspore-check-")
	} else {
		err = os.MkdirAll(dir, 0o755)
	}
	if err != nil {
		fmt.Fprintln(stderr, "diaspore check-determinism:", err)
		return exitTrouble
	}

	// The two runs are sequential, so they cannot affect each other.
	paths := [2]string{filepath.Join(dir, "run1.trace.jsonl"), filepath.Join(dir, "run2.trace.jsonl")}
	var results [2]run.Result
	for i, path := range paths {
		res, err := traceTo(cfg, s, path)
		if err != nil {
			fmt.Fprintf(stderr, "diaspore check-determinism: run %d of seed %d: %v\n", i+1, s, err)
			fmt.Fprintf(stderr, "trace so far: %s\n", path)
			return exitTrouble
		}
		results[i] = res
	}

	if results[0].TraceHash == results[1].TraceHash {
		fmt.Fprintf(stdout, "deterministic: seed %d gave the same trace twice (%d events, sha256 %s)\n",
			s, results[0].Sim.Steps, results[0].TraceHash)
		if temp {
			os.RemoveAll(dir)
		}
		return exitSame
	}

	line, a, b, err := firstDifference(paths[0], paths[1])
	if err != nil {
		fmt.Fprintln(stderr, "diaspore check-determinism:", err)
		return exitTrouble
	}
	col := firstDifferentByte(a, b)
	fmt.Fprintf(stdout, "not deterministic: seed %d gave two different traces\n", s)
	fmt.Fprintf(stdout, "  run 1 sha256: %s\n  run 2 sha256: %s\n", results[0].TraceHash, results[1].TraceHash)
	fmt.Fprintf(stdout, "first difference at trace line %d, column %d:\n", line, col)
	fmt.Fprintf(stdout, "  run 1: %s\n  run 2: %s\n", snippet(a, col), snippet(b, col))
	if why := explain(a, b); why != "" {
		fmt.Fprintln(stdout, why)
	}
	fmt.Fprintf(stdout, "both traces are kept in %s\n", dir)
	return exitDiffer
}

// traceTo runs seed s of cfg once through run.Seed and writes its trace to path.
func traceTo(cfg *config.Config, s uint64, path string) (run.Result, error) {
	tw, err := trace.Create(path)
	if err != nil {
		return run.Result{}, err
	}
	res, err := run.Seed(cfg, s, run.Options{Trace: tw})
	return res, errors.Join(err, tw.Close())
}

// firstDifference returns the number of the first line that differs between two files, counting from 1,
// and both lines without their newline. A file that has already ended gives an empty line.
func firstDifference(pathA, pathB string) (int, string, string, error) {
	fa, err := os.Open(pathA)
	if err != nil {
		return 0, "", "", err
	}
	defer fa.Close()
	fb, err := os.Open(pathB)
	if err != nil {
		return 0, "", "", err
	}
	defer fb.Close()

	ra, rb := bufio.NewReader(fa), bufio.NewReader(fb)
	for n := 1; ; n++ {
		a, errA := ra.ReadString('\n')
		b, errB := rb.ReadString('\n')
		for _, err := range []error{errA, errB} {
			if err != nil && !errors.Is(err, io.EOF) {
				return 0, "", "", err
			}
		}
		if a != b {
			return n, strings.TrimSuffix(a, "\n"), strings.TrimSuffix(b, "\n"), nil
		}
		if errA != nil || errB != nil {
			return 0, "", "", errors.New("the two traces hash differently but every line matches")
		}
	}
}

// firstDifferentByte returns the column, counting from 1, of the first byte where a and b differ.
func firstDifferentByte(a, b string) int {
	i := 0
	for i < len(a) && i < len(b) && a[i] == b[i] {
		i++
	}
	return i + 1
}

// snippet shows up to shown bytes of a line around col, so a long line still shows where it differs.
func snippet(s string, col int) string {
	if s == "" {
		return "(the trace ended here)"
	}
	if len(s) <= shown {
		return s
	}
	start := max(0, min(col-1-shown/4, len(s)-shown))
	end := start + shown
	out := s[start:end]
	if start > 0 {
		out = "..." + out
	}
	if end < len(s) {
		out += "..."
	}
	return out
}

// explain says what the first differing trace line means, so the report points at the floret and the rule to
// check, not only at a line. A step line holds the event Diaspore sent and the reply it got back: the same event
// with a different reply means that floret's handler is not deterministic.
func explain(a, b string) string {
	type line struct {
		Kind  string          `json:"kind"`
		Node  string          `json:"node"`
		Event json.RawMessage `json:"event"`
		Reply json.RawMessage `json:"reply"`
	}
	var la, lb line
	if json.Unmarshal([]byte(a), &la) != nil || json.Unmarshal([]byte(b), &lb) != nil {
		return ""
	}
	if la.Kind != "step" || lb.Kind != "step" || la.Node != lb.Node {
		return ""
	}
	if bytes.Equal(la.Event, lb.Event) && !bytes.Equal(la.Reply, lb.Reply) {
		return fmt.Sprintf("likely cause: %s got the same event and replied differently, so its handler is not deterministic.\n"+
			"  Check it against the rules in PROTOCOL.md section 6: no real clock, no randomness except rand_seed, and nothing\n"+
			"  that depends on map order, threads, or the environment. Section 10 lists the traps in each language.", la.Node)
	}
	return ""
}
