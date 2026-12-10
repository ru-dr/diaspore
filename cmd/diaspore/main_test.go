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
		{nil, 2, "usage: diaspore"},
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
