package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

// writeRing builds the ring floret and writes a config for it next to it, in a temp folder.
func writeRing(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "ring")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	if msg, err := exec.Command("go", "build", "-o", bin, filepath.Join("..", "..", "testdata", "ring")).CombinedOutput(); err != nil {
		t.Fatalf("building ring: %v\n%s", err, msg)
	}
	cfg := fmt.Sprintf("version: 1\nnodes:\n  count: 3\n  command: ./%s\nnetwork:\n  delay: 1ms-5ms\nrun:\n  duration: 5s\n", filepath.Base(bin))
	path := filepath.Join(dir, "diaspore.yaml")
	if err := os.WriteFile(path, []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestRunWritesTraceAndStderr(t *testing.T) {
	cfg := writeRing(t)
	out := filepath.Join(t.TempDir(), "out")
	var stdout, stderr bytes.Buffer
	if code := dispatch([]string{"run", "-seed", "4217", "-config", cfg, "-out", out}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "seed 4217: queue empty") || !strings.Contains(stdout.String(), "sha256: ") {
		t.Fatalf("unexpected output: %s", stdout.String())
	}
	if _, err := os.Stat(filepath.Join(out, "trace.jsonl")); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"n1", "n2", "n3"} {
		if _, err := os.Stat(filepath.Join(out, "stderr", n+".log")); err != nil {
			t.Fatalf("missing stderr file for %s: %v", n, err)
		}
	}

	var again bytes.Buffer
	dispatch([]string{"run", "-seed", "4217", "-config", cfg, "-out", filepath.Join(t.TempDir(), "o2")}, &again, &stderr)
	hash := func(s string) string { return s[strings.Index(s, "sha256: "):] }
	if hash(again.String()) != hash(stdout.String()) {
		t.Fatal("the same seed printed a different hash")
	}
}

// TestRunWritesHistory: a config with a workload also gets history.jsonl, one line per request.
func TestRunWritesHistory(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "kv")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	if msg, err := exec.Command("go", "build", "-o", bin, filepath.Join("..", "..", "testdata", "kv")).CombinedOutput(); err != nil {
		t.Fatalf("building kv: %v\n%s", err, msg)
	}
	cfg := fmt.Sprintf("version: 1\nnodes:\n  count: 3\n  command: ./%s\nworkload:\n  type: kv\n  clients: 2\n  ops: 10\nrun:\n  duration: 5s\n", filepath.Base(bin))
	path := filepath.Join(dir, "diaspore.yaml")
	if err := os.WriteFile(path, []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "out")
	var stdout, stderr bytes.Buffer
	if code := dispatch([]string{"run", "-seed", "9", "-config", path, "-out", out}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	hist, err := os.ReadFile(filepath.Join(out, "history.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(hist), "\n"); n != 10 {
		t.Fatalf("history.jsonl has %d lines, want 10:\n%s", n, hist)
	}
}

// TestRunChecksHistory: with checkers in the config, run prints each verdict, and a failed checker exits 1.
func TestRunChecksHistory(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "kvnode")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	if msg, err := exec.Command("go", "build", "-o", bin, filepath.Join("..", "..", "examples", "kv")).CombinedOutput(); err != nil {
		t.Fatalf("building kv: %v\n%s", err, msg)
	}
	for bug, want := range map[string]struct {
		code int
		line string
	}{
		"none":        {0, "acked-writes: pass\n"},
		"stale-reads": {1, "acked-writes: FAIL, "},
	} {
		cfg := fmt.Sprintf("version: 1\nnodes:\n  count: 3\n  command: [./%s, -bug, %s]\nnetwork:\n  delay: 1ms-20ms\n"+
			"workload:\n  type: kv\n  clients: 3\n  ops: 100\nfaults:\n  - fault: delay\n    chance: 0.1\n    amount: 50ms-150ms\n"+
			"checkers: [acked-writes]\nrun:\n  duration: 60s\n", filepath.Base(bin), bug)
		path := filepath.Join(dir, bug+".yaml")
		if err := os.WriteFile(path, []byte(cfg), 0o644); err != nil {
			t.Fatal(err)
		}
		var stdout, stderr bytes.Buffer
		code := dispatch([]string{"run", "-seed", "1", "-config", path, "-out", filepath.Join(t.TempDir(), "out")}, &stdout, &stderr)
		if code != want.code || !strings.Contains(stdout.String(), want.line) {
			t.Errorf("%s: exit %d, want %d, with %q in:\n%s%s", bug, code, want.code, want.line, stdout.String(), stderr.String())
		}
		if bug == "stale-reads" && !strings.Contains(stdout.String(), "was acked at") {
			t.Errorf("stale-reads: want the first violations printed:\n%s", stdout.String())
		}
	}
}

func TestUsageErrors(t *testing.T) {
	for _, c := range []struct {
		args []string
		code int
		msg  string
	}{
		{[]string{"fly"}, 2, `unknown command "fly"`},
		{[]string{"run"}, 2, "-seed is required"},
		{[]string{"run", "-seed", "-4"}, 2, "is not a whole number"},
		{[]string{"run", "-seed", "1", "extra"}, 2, `unexpected argument "extra"`},
		{[]string{"run", "-seed", "1", "-config", "nope.yaml"}, 1, "nope.yaml"},
	} {
		var stdout, stderr bytes.Buffer
		code := dispatch(c.args, &stdout, &stderr)
		if code != c.code || !strings.Contains(stderr.String(), c.msg) {
			t.Errorf("%v: exit %d, stderr %q; want exit %d containing %q", c.args, code, stderr.String(), c.code, c.msg)
		}
	}
}

func TestRunReportsConfigErrors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.yaml")
	os.WriteFile(path, []byte("version: 1\nnodes:\n  count: 3\n  command: x\nrun:\n  duration: 5 seconds\n"), 0o644)
	var stdout, stderr bytes.Buffer
	if code := dispatch([]string{"run", "-seed", "1", "-config", path}, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), `run.duration: "5 seconds" is not a duration`) {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
}

// TestMarkMatchesBrandAsset: the embedded copy must stay identical to docs/assets/mark-color.svg.
func TestMarkMatchesBrandAsset(t *testing.T) {
	want, err := os.ReadFile(filepath.Join("..", "..", "docs", "assets", "mark-color.svg"))
	if err != nil {
		t.Fatal(err)
	}
	if markSVG != string(want) {
		t.Fatal("cmd/diaspore/mark.svg differs from docs/assets/mark-color.svg; copy the asset again")
	}
}

// TestMarkRows: one terminal row per row of the mark, and every bar of the SVG drawn as its own run of cells.
func TestMarkRows(t *testing.T) {
	rows, pos := markRows()
	if len(rows) != 25 {
		t.Fatalf("the mark has 25 rows, got %d", len(rows))
	}
	runs := 0
	for _, r := range rows {
		runs += len(strings.Fields(r))
	}
	if want := strings.Count(markSVG, "<rect"); runs != want {
		t.Fatalf("drew %d bars, the mark has %d", runs, want)
	}
	if pos[0] < 0 || pos[24] > 1 || pos[0] >= pos[24] {
		t.Fatalf("gradient positions run from %v to %v", pos[0], pos[24])
	}
}

func TestGradientEnds(t *testing.T) {
	if gradientAt(gradientLight, 0) != gradientLight[0] || gradientAt(gradientLight, 0.45) != gradientLight[1] || gradientAt(gradientLight, 1) != gradientLight[2] {
		t.Fatal("the gradient must hit each brand stop exactly")
	}
	if got := colorize("x", [3]uint8{1, 2, 3}); got != "\x1b[38;2;1;2;3mx\x1b[0m" {
		t.Fatalf("colorize = %q", got)
	}
}

// TestBanner: version and the first-run screen show the seed and the name, in plain text with no color.
func TestBanner(t *testing.T) {
	for _, args := range [][]string{{"version"}, {"--version"}, nil} {
		var stdout, stderr bytes.Buffer
		if code := dispatch(args, &stdout, &stderr); code != 0 {
			t.Fatalf("%v: exit %d", args, code)
		}
		out := stdout.String()
		if !strings.Contains(out, "▆▆▆▆▆▆▆▆▆▆▆▆▆▆") || !strings.Contains(out, "Diaspore") || !strings.Contains(out, "version ") {
			t.Fatalf("%v: banner missing the seed or the name:\n%s", args, out)
		}
		if strings.Contains(out, "\x1b") {
			t.Fatalf("%v: output that is not a terminal must not get color escapes", args)
		}
	}
	var stdout, stderr bytes.Buffer
	dispatch(nil, &stdout, &stderr)
	if !strings.Contains(stdout.String(), "usage: diaspore") {
		t.Fatal("the first-run screen should end with the usage")
	}
	stdout.Reset()
	dispatch([]string{"help"}, &stdout, &stderr)
	if strings.Contains(stdout.String(), "▆") || !strings.HasPrefix(stdout.String(), "Diaspore: seeds for failures.") {
		t.Fatalf("help prints only the name, not the seed:\n%s", stdout.String())
	}
}

// TestColorBanner: with color, every row's bars take the gradient, and the text uses one solid color per
// word, only on the name, "Seeds", "failures", and the version.
func TestColorBanner(t *testing.T) {
	out := banner(true)
	for i, l := range strings.Split(strings.Trim(out, "\n"), "\n") {
		if !strings.HasPrefix(l, "  \x1b[38;2;") {
			t.Fatalf("row %d's bars are not colored: %q", i, l)
		}
	}
	for _, word := range []string{"Diaspore", "Seeds", "failures", version} {
		if !regexp.MustCompile("\x1b\\[(1;)?38;2;\\d+;\\d+;\\d+m" + word + "\x1b\\[0m").MatchString(out) {
			t.Fatalf("%q should be one solid color", word)
		}
	}
	if strings.Contains(out, "38;2;") && regexp.MustCompile("38;2;[^m]*m.\x1b\\[").MatchString(out) {
		t.Fatal("text must not be colored one letter at a time")
	}
	for _, plain := range []string{"Deterministic simulation and failure", "github.com/ru-dr/diaspore"} {
		if !strings.Contains(out, plain) || strings.Contains(out, "m"+plain+"\x1b[0m") {
			t.Fatalf("%q should stay in the terminal's color", plain)
		}
	}
}

// buildKV builds the example kv floret into dir, with extra go build flags, and returns the command to run it.
func buildKV(t *testing.T, dir string, flags ...string) string {
	t.Helper()
	bin := filepath.Join(dir, "kvnode")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	args := append(append([]string{"build"}, flags...), "-o", bin, filepath.Join("..", "..", "examples", "kv"))
	if msg, err := exec.Command("go", args...).CombinedOutput(); err != nil {
		t.Fatalf("building kv: %v\n%s", err, msg)
	}
	return "./" + filepath.Base(bin)
}

// TestDandelionThenReplay is CP19 end to end: a sweep finds the planted flush bug and writes a .pappus, replay
// gives the same trace hash, and replay warns, and still runs, once the floret program changed.
func TestDandelionThenReplay(t *testing.T) {
	dir := t.TempDir()
	cmd := buildKV(t, dir)
	cfg := "version: 1\nnodes:\n  count: 3\n  command: " + cmd + "\nnetwork:\n  delay: 1ms-20ms\n" +
		"workload:\n  type: kv\n  clients: 3\n  ops: 100\nfaults:\n  - fault: crash\n    every: 500ms-2s\n    restart_after: 100ms-1s\n    nodes: [n1]\n" +
		"checkers: [acked-writes]\nrun:\n  duration: 30s\n"
	path := filepath.Join(dir, "diaspore.yaml")
	if err := os.WriteFile(path, []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "sweep")
	var stdout, stderr bytes.Buffer
	code := dispatch([]string{"dandelion", "-seeds", "1-30", "-workers", "4", "-config", path, "-out", out}, &stdout, &stderr)
	if code != 1 || !strings.Contains(stdout.String(), "acked-writes: get by") {
		t.Fatalf("dandelion: exit %d, want 1 with a failing seed:\n%s%s", code, stdout.String(), stderr.String())
	}
	if _, err := os.Stat(filepath.Join(out, "sweep.json")); err != nil {
		t.Fatal(err)
	}
	found, _ := filepath.Glob(filepath.Join(out, "*.pappus"))
	if len(found) == 0 {
		t.Fatal("no .pappus written")
	}

	for i := 0; i < 2; i++ {
		stdout.Reset()
		stderr.Reset()
		code = dispatch([]string{"replay", "-dir", dir, "-out", filepath.Join(t.TempDir(), "r"), found[0]}, &stdout, &stderr)
		if code != 0 || !strings.Contains(stdout.String(), "same trace") || !strings.Contains(stdout.String(), "acked-writes: FAIL") {
			t.Fatalf("replay %d: exit %d, want 0 with the same trace and the failure:\n%s%s", i+1, code, stdout.String(), stderr.String())
		}
		if strings.Contains(stderr.String(), "warning") {
			t.Fatalf("replay %d warned with nothing changed: %s", i+1, stderr.String())
		}
	}

	// -trimpath gives a different binary that behaves the same: replay warns, and the trace still matches.
	buildKV(t, dir, "-trimpath")
	stdout.Reset()
	stderr.Reset()
	code = dispatch([]string{"replay", "-dir", dir, "-out", filepath.Join(t.TempDir(), "r"), found[0]}, &stdout, &stderr)
	if code != 0 || !strings.Contains(stderr.String(), "warning: floret program "+cmd+" changed") {
		t.Fatalf("replay after a rebuild: exit %d, want 0 and a warning:\n%s%s", code, stdout.String(), stderr.String())
	}
}

func TestDandelionUsage(t *testing.T) {
	for _, c := range []struct {
		args []string
		msg  string
	}{
		{[]string{"dandelion"}, "-seeds is required"},
		{[]string{"dandelion", "-seeds", "9-1"}, "runs backwards"},
		{[]string{"dandelion", "-seeds", "1-5", "-workers", "0"}, "at least 1"},
		{[]string{"replay"}, "usage: diaspore replay"},
		{[]string{"replay", "missing.pappus"}, "missing.pappus"},
	} {
		var stdout, stderr bytes.Buffer
		if code := dispatch(c.args, &stdout, &stderr); code != 2 || !strings.Contains(stderr.String(), c.msg) {
			t.Errorf("%v: exit %d, stderr %q; want 2 containing %q", c.args, code, stderr.String(), c.msg)
		}
	}
}
