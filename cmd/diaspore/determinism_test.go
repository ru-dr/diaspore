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

// buildFloret builds testdata/<name> into a temp folder and returns the binary's path.
func buildFloret(t *testing.T, name string) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), name)
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	if msg, err := exec.Command("go", "build", "-o", bin, filepath.Join("..", "..", "testdata", name)).CombinedOutput(); err != nil {
		t.Fatalf("building %s: %v\n%s", name, err, msg)
	}
	return bin
}

// writeConfig writes a diaspore.yaml for count copies of prog, with a seeded network delay, and returns its path.
// Single quotes keep a Windows path's backslashes as they are.
func writeConfig(t *testing.T, prog string, count int, duration string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "diaspore.yaml")
	yaml := fmt.Sprintf("version: 1\nnodes:\n  count: %d\n  command: ['%s']\nnetwork:\n  delay: 1ms-5ms\nrun:\n  duration: %s\n", count, prog, duration)
	if err := os.WriteFile(path, []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// checkDet runs check-determinism with args and returns the exit code and both outputs.
func checkDet(args ...string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	code := dispatch(append([]string{"check-determinism"}, args...), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

// TestRingIsDeterministic is the build guide's first CP12 test: a well-behaved floret passes.
func TestRingIsDeterministic(t *testing.T) {
	cfg := writeConfig(t, buildFloret(t, "ring"), 3, "1s")
	code, out, errOut := checkDet("-seed", "42", "-config", cfg)
	if code != exitSame || !strings.HasPrefix(out, "deterministic: seed 42") {
		t.Fatalf("exit %d\nstdout: %s\nstderr: %s", code, out, errOut)
	}
}

// TestClockReaderIsCaught is the second CP12 test: a floret that reads the real clock fails,
// and the report points at the first line that differs.
func TestClockReaderIsCaught(t *testing.T) {
	cfg := writeConfig(t, buildFloret(t, "clock-reader"), 1, "3ms")
	keep := t.TempDir()
	code, out, errOut := checkDet("-seed", "42", "-config", cfg, "-keep", keep)
	if code != exitDiffer {
		t.Fatalf("exit %d, want %d\nstdout: %s\nstderr: %s", code, exitDiffer, out, errOut)
	}
	// Line 1 is the init step, which never changes. Line 2 is the first timer, which logs the real clock.
	for _, want := range []string{"not deterministic: seed 42", "first difference at trace line 2", `"now=`, keep,
		"likely cause: n1 got the same event and replied differently", "PROTOCOL.md section 6"} {
		if !strings.Contains(out, want) {
			t.Errorf("report is missing %q:\n%s", want, out)
		}
	}
	for _, name := range []string{"run1.trace.jsonl", "run2.trace.jsonl"} {
		if _, err := os.Stat(filepath.Join(keep, name)); err != nil {
			t.Errorf("trace not kept: %v", err)
		}
	}
}

// TestRingJSPassesCheckDeterminism is CP22's test that waited for CP12: the JavaScript floret's own config passes.
func TestRingJSPassesCheckDeterminism(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("CI must run the JavaScript floret, but node is not on PATH")
		}
		t.Skip("node is not installed")
	}
	cfg := filepath.Join("..", "..", "examples", "ring-js", "diaspore.yaml")
	code, out, errOut := checkDet("-seed", "42", "-config", cfg)
	if code != exitSame {
		t.Fatalf("exit %d\nstdout: %s\nstderr: %s", code, out, errOut)
	}
}

// TestTroubleIsNotDifference: a usage, config, or run problem exits 2, never 1, so scripts can tell them apart.
func TestTroubleIsNotDifference(t *testing.T) {
	ring := writeConfig(t, buildFloret(t, "ring"), 3, "1s")
	cases := map[string][]string{
		"no seed":        {"-config", ring},
		"bad seed":       {"-seed", "-4", "-config", ring},
		"missing config": {"-seed", "1", "-config", filepath.Join(t.TempDir(), "nope.yaml")},
		"extra argument": {"-seed", "1", "-config", ring, "extra"},
		"floret missing": {"-seed", "1", "-config", writeConfig(t, filepath.Join(t.TempDir(), "no-such-floret"), 1, "1s")},
	}
	for name, args := range cases {
		if code, _, _ := checkDet(args...); code != exitTrouble {
			t.Errorf("%s: exit %d, want %d", name, code, exitTrouble)
		}
	}
}

func TestSnippetShowsTheDifference(t *testing.T) {
	long := strings.Repeat("a", 1000) + "X" + strings.Repeat("b", 1000)
	got := snippet(long, 1001)
	if !strings.Contains(got, "X") || !strings.HasPrefix(got, "...") || !strings.HasSuffix(got, "...") {
		t.Fatalf("snippet around column 1001 = %q", got)
	}
	if snippet("", 1) != "(the trace ended here)" {
		t.Fatal("an ended trace should say so")
	}
}
