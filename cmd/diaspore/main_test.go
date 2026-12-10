package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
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

// TestSeedArtMatchesBrandAsset: the embedded copy must stay identical to docs/assets/seed.txt.
func TestSeedArtMatchesBrandAsset(t *testing.T) {
	want, err := os.ReadFile(filepath.Join("..", "..", "docs", "assets", "seed.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if seedArt != string(want) {
		t.Fatal("cmd/diaspore/seed.txt differs from docs/assets/seed.txt; copy the asset again")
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
		if !strings.Contains(out, "━━━━━━━━━━━━━━━") || !strings.Contains(out, "▪") || !strings.Contains(out, "Diaspore") || !strings.Contains(out, "version ") {
			t.Fatalf("%v: banner missing the seed or the name:\n%s", args, out)
		}
		if strings.Contains(out, "\x1b") {
			t.Fatalf("%v: the banner must not use color escapes", args)
		}
		if len(strings.Split(strings.TrimRight(seedArt, "\n"), "\n")) > strings.Count(out, "\n") {
			t.Fatalf("%v: banner dropped rows of the seed", args)
		}
	}
	var stdout, stderr bytes.Buffer
	dispatch(nil, &stdout, &stderr)
	if !strings.Contains(stdout.String(), "usage: diaspore") {
		t.Fatal("the first-run screen should end with the usage")
	}
	stdout.Reset()
	dispatch([]string{"help"}, &stdout, &stderr)
	if strings.Contains(stdout.String(), "▪") || !strings.HasPrefix(stdout.String(), "Diaspore: seeds for failures.") {
		t.Fatalf("help prints only the name, not the seed:\n%s", stdout.String())
	}
}
