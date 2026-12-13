package pappus

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/ru-dr/diaspore/internal/config"
)

// fixture writes a tiny program and a script argument into a temp folder and loads a config that names both.
func fixture(t *testing.T) *config.Config {
	t.Helper()
	dir := t.TempDir()
	prog := "prog"
	if runtime.GOOS == "windows" {
		prog += ".exe" // LookPath on Windows finds only names with an executable extension
	}
	for name, body := range map[string]string{prog: "#!/bin/sh\n", "ring.js": "// ring\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	yaml := "version: 1\nnodes:\n  count: 3\n  command: [./" + prog + ", ring.js, -hops, '5']\nnetwork:\n  delay: 1ms-20ms\n" +
		"workload:\n  type: kv\n  clients: 2\n  ops: 10\nfaults:\n  - fault: drop\n    chance: 0.05\n  - fault: crash\n    every: 1s-4s\n    restart_after: 100ms-1s\n    nodes: [n1]\n" +
		"checkers: [acked-writes]\nrun:\n  duration: 60s\n"
	path := filepath.Join(dir, "diaspore.yaml")
	if err := os.WriteFile(path, []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestRoundTrip(t *testing.T) {
	cfg := fixture(t)
	f := Failure{Checker: "acked-writes", Time: 83120, Reason: "write x=5 was acked, then lost", Count: 2}
	p, err := New("v0.1.0", cfg, 48213, filepath.Dir(cfg.Dir), strings.Repeat("ab", 32), f)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), Name(48213))
	if err := p.Write(path); err != nil {
		t.Fatal(err)
	}
	got, err := Read(path)
	if err != nil {
		t.Fatal(err)
	}
	// Dir is where the config was loaded from, never written: the .pappus keeps its own Dir instead.
	want := *p
	wantCfg := *p.Config
	wantCfg.Dir = ""
	want.Config = &wantCfg
	if !reflect.DeepEqual(got, &want) {
		t.Fatalf("read back a different file:\n got %+v %+v\nwant %+v %+v", got, *got.Config, want, wantCfg)
	}
	if p.Dir != filepath.Base(cfg.Dir) {
		t.Errorf("Dir %q, want it relative to the sweep's folder: %q", p.Dir, filepath.Base(cfg.Dir))
	}
	// The same failure gives the same bytes: nothing in the file depends on when it was written.
	a, _ := p.Encode()
	b, _ := got.Encode()
	if string(a) != string(b) {
		t.Fatal("encoding is not stable")
	}
}

func TestProgramsHashesScriptArguments(t *testing.T) {
	progs, err := Programs(fixture(t))
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, p := range progs {
		paths = append(paths, p.Path)
		if len(p.SHA256) != 64 {
			t.Errorf("%s: hash %q", p.Path, p.SHA256)
		}
	}
	if want := []string{"./" + progName(), "ring.js"}; !reflect.DeepEqual(paths, want) {
		t.Fatalf("hashed %v, want %v (flags and numbers are not files)", paths, want)
	}
}

func TestChangedProgramWarns(t *testing.T) {
	cfg := fixture(t)
	p, err := New("dev", cfg, 1, cfg.Dir, "h", Failure{Checker: CheckerRun})
	if err != nil {
		t.Fatal(err)
	}
	if lines := p.Changed(p.Programs); len(lines) != 0 {
		t.Fatalf("unchanged programs reported: %v", lines)
	}
	if err := os.WriteFile(filepath.Join(cfg.Dir, "ring.js"), []byte("// fixed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	now, err := Programs(cfg)
	if err != nil {
		t.Fatal(err)
	}
	lines := p.Changed(now)
	if len(lines) != 1 || !strings.HasPrefix(lines[0], "ring.js changed") {
		t.Fatalf("got %v, want one line saying ring.js changed", lines)
	}
}

func TestDecodeRefuses(t *testing.T) {
	for name, body := range map[string]string{
		"newer format":  `{"pappus": 2}`,
		"unknown field": `{"pappus": 1, "extra": true}`,
		"no config":     `{"pappus": 1, "trace_hash": "h"}`,
		"no hash":       `{"pappus": 1, "config": {"version": 1, "nodes": {"count": 1, "command": ["x"]}}}`,
	} {
		if _, err := Decode([]byte(body)); err == nil {
			t.Errorf("%s: decoded without an error", name)
		}
	}
}

func TestResolve(t *testing.T) {
	p := &File{Dir: "examples/kv", Config: &config.Config{Version: 1}}
	wd := filepath.FromSlash("/work/diaspore")
	cfg, _ := p.Resolve(wd, "")
	if want := filepath.Join(wd, "examples", "kv"); cfg.Dir != want {
		t.Errorf("Dir %q, want %q", cfg.Dir, want)
	}
	cfg, _ = p.Resolve(wd, "other")
	if want := filepath.Join(wd, "other"); cfg.Dir != want {
		t.Errorf("with -dir: Dir %q, want %q", cfg.Dir, want)
	}
	if p.Config.Dir != "" {
		t.Error("Resolve changed the .pappus's own config")
	}
}

func progName() string {
	if runtime.GOOS == "windows" {
		return "prog.exe"
	}
	return "prog"
}
