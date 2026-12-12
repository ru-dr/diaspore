package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func f64(v float64) *float64 { return &v }

// TestAppendixExampleLoads is the build guide's first CP13 check: the diaspore.yaml in Appendix B loads.
func TestAppendixExampleLoads(t *testing.T) {
	c, err := Load(filepath.Join("testdata", "appendix.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	want := Config{
		Version:  1,
		Nodes:    Nodes{Count: 3, Command: []string{"./kvnode"}},
		Workload: &Workload{Type: WorkloadKV, Clients: 3, Ops: 200},
		Faults: []Fault{
			{Fault: FaultDelay, Amount: &Range{1_000, 50_000}},
			{Fault: FaultDrop, Chance: f64(0.02)},
			{Fault: FaultCrash, Every: &Range{5_000_000, 20_000_000}, RestartAfter: &Range{1_000_000, 3_000_000}},
		},
		Checkers: []string{CheckAckedWrites},
		Run:      Run{Duration: 120_000_000},
	}
	dir := c.Dir
	c.Dir = ""
	if !reflect.DeepEqual(*c, want) {
		t.Fatalf("got  %+v\nwant %+v", *c, want)
	}
	if got := c.NodeNames(); !reflect.DeepEqual(got, []string{"n1", "n2", "n3"}) {
		t.Fatalf("NodeNames() = %v", got)
	}
	c.Dir = dir
	abs, _ := filepath.Abs("testdata")
	if got := c.Argv(); !reflect.DeepEqual(got, []string{filepath.Join(abs, "kvnode")}) {
		t.Fatalf("Argv() = %v, want ./kvnode next to the file", got)
	}
}

// minimal is the smallest valid config. Tests change one line of it.
const minimal = `version: 1
nodes:
  count: 3
  command: ./kvnode
run:
  duration: 120s
`

func parseErr(t *testing.T, src string) string {
	t.Helper()
	_, err := Parse([]byte(src), "diaspore.yaml")
	if err == nil {
		t.Fatalf("want an error for:\n%s", src)
	}
	return err.Error()
}

func wantErr(t *testing.T, src string, pieces ...string) {
	t.Helper()
	msg := parseErr(t, src)
	for _, p := range pieces {
		if !strings.Contains(msg, p) {
			t.Errorf("error does not contain %q:\n%s", p, msg)
		}
	}
}

func TestMinimalLoadsWithDefaults(t *testing.T) {
	c, err := Parse([]byte(minimal), "diaspore.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if c.Workload != nil || c.Faults != nil || c.Checkers != nil {
		t.Fatalf("optional sections should default to empty: %+v", c)
	}
}

// TestUnknownFieldsRejected is the build guide's second CP13 check, at every level of the file.
func TestUnknownFieldsRejected(t *testing.T) {
	wantErr(t, minimal+"seed: 4\n", "diaspore.yaml:7:1: seed: unknown field; the file takes version, nodes, network, workload, faults, checkers, or run")
	wantErr(t, strings.Replace(minimal, "count: 3", "cuont: 3", 1), "diaspore.yaml:3:3: nodes.cuont: unknown field; nodes takes count, command, or timeout")
	wantErr(t, minimal+"faults:\n  - fault: drop\n    amount: 5ms\n", "faults[0].amount: unknown field; faults[0] takes fault, chance, from, or to")
	wantErr(t, minimal+"faults:\n  - fault: crash\n    every: 5s\n    restart_after: 1s\n    chance: 0.5\n", "faults[0].chance: unknown field; faults[0] takes fault, every, restart_after, or nodes")
}

// TestBadDurationRejected is the build guide's third CP13 check.
func TestBadDurationRejected(t *testing.T) {
	wantErr(t, strings.Replace(minimal, "120s", "5 seconds", 1),
		`diaspore.yaml:6:13: run.duration: "5 seconds" is not a duration; write a number and a unit with no space, like 120s, 50ms, or 1m30s`)
	wantErr(t, strings.Replace(minimal, "120s", "120", 1), `run.duration: "120" is not a duration`)
	wantErr(t, strings.Replace(minimal, "120s", "-5s", 1), `run.duration: "-5s" is negative`)
	wantErr(t, strings.Replace(minimal, "120s", "1500ns", 1), "finer than a microsecond")
	wantErr(t, strings.Replace(minimal, "120s", "0s", 1), "run.duration: must be more than 0")
}

func TestRequiredFields(t *testing.T) {
	wantErr(t, "nodes:\n  count: 1\n  command: x\n", "diaspore.yaml:1:1: version: is required", "run: is required")
	wantErr(t, strings.Replace(minimal, "  command: ./kvnode\n", "", 1), "nodes.command: is required")
	wantErr(t, strings.Replace(minimal, "version: 1", "version: 2", 1), "version: is 2; this Diaspore reads version 1")
	wantErr(t, strings.Replace(minimal, "count: 3", "count: 0", 1), "nodes.count: must be at least 1")
	wantErr(t, strings.Replace(minimal, "count: 3", "count: three", 1), `nodes.count: must be a whole number, got "three"`)
}

// TestAllErrorsAtOnce: a file with several mistakes reports all of them, so one edit fixes them all.
func TestAllErrorsAtOnce(t *testing.T) {
	src := `version: 1
nodes:
  count: -1
  command: ./kvnode
faults:
  - fault: dorp
    chance: 2
checkers: [acked-writes, acked-writes]
workload: {type: kv, clients: 1, ops: 1}
run:
  duration: 5 seconds
`
	wantErr(t, src,
		"3:10: nodes.count: must be at least 1",
		`6:12: faults[0].fault: "dorp" is not a fault; use delay, drop, duplicate, crash, or partition`,
		"8:26: checkers[1]: acked-writes is listed twice",
		`11:13: run.duration: "5 seconds" is not a duration`,
	)
}

func TestFaults(t *testing.T) {
	wantErr(t, minimal+"faults:\n  - fault: drop\n    chance: 1.5\n", `faults[0].chance: must be a number from 0 to 1, like 0.02 for 2%, got "1.5"`)
	wantErr(t, minimal+"faults:\n  - fault: drop\n", "faults[0].chance: is required")
	wantErr(t, minimal+"faults:\n  - chance: 0.1\n", "faults[0].fault: is required")
	wantErr(t, minimal+"faults:\n  - fault: delay\n    amount: 50ms-1ms\n", `"50ms-1ms" runs backwards`)
	wantErr(t, minimal+"faults:\n  - fault: crash\n    every: 0s-5s\n    restart_after: 1s\n", "faults[0].every: must start above 0")
	wantErr(t, minimal+"faults:\n  fault: drop\n", "faults: must be a list of rules")

	c, err := Parse([]byte(minimal+"faults:\n  - fault: delay\n    amount: 5ms\n  - fault: duplicate\n    chance: 0\n"), "x")
	if err != nil {
		t.Fatal(err)
	}
	want := []Fault{{Fault: FaultDelay, Amount: &Range{5_000, 5_000}}, {Fault: FaultDuplicate, Chance: f64(0)}}
	if !reflect.DeepEqual(c.Faults, want) {
		t.Fatalf("faults = %+v, want %+v", c.Faults, want)
	}
}

// TestCrashNodesAndPartition: the fields CP15 adds (ADR 0026).
func TestCrashNodesAndPartition(t *testing.T) {
	src := minimal + `faults:
  - fault: crash
    every: 5s-20s
    restart_after: 1s
    nodes: n1
  - fault: partition
    every: 10s-30s
    heal_after: 2s-5s
    groups: [[n1], [n2, n3]]
  - fault: partition
    every: 1m
    heal_after: 1s
`
	c, err := Parse([]byte(src), "x")
	if err != nil {
		t.Fatal(err)
	}
	want := []Fault{
		{Fault: FaultCrash, Every: &Range{5_000_000, 20_000_000}, RestartAfter: &Range{1_000_000, 1_000_000}, Nodes: []string{"n1"}},
		{Fault: FaultPartition, Every: &Range{10_000_000, 30_000_000}, HealAfter: &Range{2_000_000, 5_000_000}, Groups: [][]string{{"n1"}, {"n2", "n3"}}},
		{Fault: FaultPartition, Every: &Range{60_000_000, 60_000_000}, HealAfter: &Range{1_000_000, 1_000_000}},
	}
	if !reflect.DeepEqual(c.Faults, want) {
		t.Fatalf("faults = %+v\nwant %+v", c.Faults, want)
	}

	part := minimal + "faults:\n  - fault: partition\n    every: 10s\n    heal_after: 1s\n"
	wantErr(t, part+"    groups: [[n1, n2, n3]]\n", "faults[0].groups: must list at least two groups")
	wantErr(t, part+"    groups: [[n1, n2], [n2, n3]]\n", "faults[0].groups[1]: n2 is listed more than once")
	wantErr(t, part+"    groups: [[n1], [n4]]\n", `faults[0].groups[1][0]: "n4" is not a node`)
	wantErr(t, strings.Replace(part, "heal_after: 1s", "heal_after: 0s", 1), "faults[0].heal_after: must start above 0")
	wantErr(t, strings.Replace(part, "    heal_after: 1s\n", "", 1), "faults[0].heal_after: is required")
	wantErr(t, strings.Replace(part, "count: 3", "count: 1", 1), "faults[0]: a partition needs at least 2 nodes")
	wantErr(t, part+"    chance: 0.5\n", "faults[0] takes fault, every, heal_after, or groups")
	wantErr(t, minimal+"faults:\n  - fault: crash\n    every: 5s\n    restart_after: 1s\n    nodes: [n9]\n", `faults[0].nodes[0]: "n9" is not a node`)
}

func TestCheckersAndWorkload(t *testing.T) {
	wantErr(t, minimal+"checkers: [acked-writes]\n", "checkers: need a workload")
	wantErr(t, minimal+"checkers: [linearizable]\n", `"linearizable" is not a checker; use acked-writes or linearizability`)
	wantErr(t, minimal+"workload: {type: kv, clients: 0, ops: 5}\n", "workload.clients: must be at least 1")
	wantErr(t, minimal+"workload: {type: bank, clients: 1, ops: 5}\n", `"bank" is not a workload; the only type is kv`)
}

func TestCommand(t *testing.T) {
	c, err := Parse([]byte(strings.Replace(minimal, "command: ./kvnode", "command: [node, ring.js, --fast]", 1)), "x")
	if err != nil {
		t.Fatal(err)
	}
	c.Dir = "/runs"
	if got := c.Argv(); !reflect.DeepEqual(got, []string{"node", "ring.js", "--fast"}) {
		t.Fatalf("a bare program name stays for PATH: %v", got)
	}
	wantErr(t, strings.Replace(minimal, "command: ./kvnode", "command: []", 1), "nodes.command: names no program")
	wantErr(t, strings.Replace(minimal, "command: ./kvnode", "command: 5", 1), "nodes.command: must be text")
	wantErr(t, strings.Replace(minimal, "command: ./kvnode", "command: {a: b}", 1), "nodes.command: must be a program")
}

func TestFileShape(t *testing.T) {
	wantErr(t, "", "diaspore.yaml: the file is empty")
	wantErr(t, minimal+"---\n"+minimal, "only one YAML document is allowed")
	wantErr(t, "- 1\n- 2\n", "must be a mapping")
	wantErr(t, minimal+"run:\n  duration: 5s\n", "run: listed twice")
	wantErr(t, "version: [1\n", "diaspore.yaml: yaml:")
}

func TestLoadMissingFile(t *testing.T) {
	if _, err := Load(filepath.Join(t.TempDir(), "nope.yaml")); err == nil || !os.IsNotExist(unwrapAll(err)) {
		t.Fatalf("want a not-exist error, got %v", err)
	}
}

func unwrapAll(err error) error {
	for {
		u, ok := err.(interface{ Unwrap() error })
		if !ok {
			return err
		}
		err = u.Unwrap()
	}
}

func TestParseRange(t *testing.T) {
	for _, c := range []struct {
		in   string
		want Range
	}{
		{"5s", Range{5_000_000, 5_000_000}},
		{"0s-5ms", Range{0, 5_000}},
		{"1us-1µs", Range{1, 1}},
		{"1m30s-2h", Range{90_000_000, 7_200_000_000}},
	} {
		got, err := ParseRange(c.in)
		if err != nil || got != c.want {
			t.Errorf("ParseRange(%q) = %v, %v; want %v", c.in, got, err, c.want)
		}
	}
	for _, in := range []string{"", "-", "5s-", "1ms - 5ms", "5s-1s-2s", " 5s"} {
		if _, err := ParseRange(in); err == nil {
			t.Errorf("ParseRange(%q) should fail", in)
		}
	}
}

// TestJSONRoundTrip: the resolved config a .pappus holds reads back to the same Config.
func TestJSONRoundTrip(t *testing.T) {
	c, err := Load(filepath.Join("testdata", "appendix.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"amount":"1ms-50ms"`) || !strings.Contains(string(data), `"duration":"2m0s"`) {
		t.Fatalf("durations should be written with units: %s", data)
	}
	var back Config
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatal(err)
	}
	back.Dir = c.Dir
	if !reflect.DeepEqual(&back, c) {
		t.Fatalf("round trip changed the config:\n%+v\n%+v", back, *c)
	}
}

// TestTimeout: the watchdog limit ADR 0010 says diaspore.yaml can change.
func TestTimeout(t *testing.T) {
	c, err := Parse([]byte(strings.Replace(minimal, "  command: ./kvnode\n", "  command: ./kvnode\n  timeout: 2.5s\n", 1)), "x")
	if err != nil {
		t.Fatal(err)
	}
	if c.Nodes.Timeout != 2500*time.Millisecond {
		t.Fatalf("timeout = %v, want 2.5s", c.Nodes.Timeout)
	}
	m, _ := Parse([]byte(minimal), "x")
	if m.Nodes.Timeout != 0 {
		t.Fatalf("a missing timeout should stay 0 for the default, got %v", m.Nodes.Timeout)
	}
	wantErr(t, strings.Replace(minimal, "  command: ./kvnode\n", "  command: ./kvnode\n  timeout: 0s\n", 1), `nodes.timeout: "0s" is not a timeout`)
	wantErr(t, strings.Replace(minimal, "  command: ./kvnode\n", "  command: ./kvnode\n  timeout: soon\n", 1), `nodes.timeout: "soon" is not a timeout`)
}

// TestNetworkAndMatching: the base delay (CP6) and which messages a fault rule matches (CP14).
func TestNetworkAndMatching(t *testing.T) {
	src := minimal + `network:
  delay: 1ms-5ms
faults:
  - fault: drop
    chance: 1
    from: n1
    to: [n2, n3]
`
	c, err := Parse([]byte(src), "x")
	if err != nil {
		t.Fatal(err)
	}
	if c.Network.Delay != (Range{1_000, 5_000}) {
		t.Fatalf("network.delay = %v", c.Network.Delay)
	}
	f := c.Faults[0]
	if !reflect.DeepEqual(f.From, []string{"n1"}) || !reflect.DeepEqual(f.To, []string{"n2", "n3"}) {
		t.Fatalf("from/to = %v %v", f.From, f.To)
	}
	m, _ := Parse([]byte(minimal), "x")
	if m.Network.Delay != (Range{}) {
		t.Fatalf("a missing network.delay should be 0s, got %v", m.Network.Delay)
	}
	wantErr(t, minimal+"faults:\n  - fault: drop\n    chance: 1\n    to: n4\n", `faults[0].to: "n4" is not a node; nodes are n1 to n3`)
	wantErr(t, minimal+"faults:\n  - fault: drop\n    chance: 1\n    from: []\n", "faults[0].from: is empty; leave it out to match any node")
	wantErr(t, minimal+"faults:\n  - fault: crash\n    every: 5s\n    restart_after: 1s\n    to: n1\n", "faults[0].to: unknown field")
	wantErr(t, minimal+"network:\n  delay: fast\n", `network.delay: "fast" is not a duration`)
	wantErr(t, minimal+"network:\n  latency: 5ms\n", "network.latency: unknown field; network takes delay")
}
