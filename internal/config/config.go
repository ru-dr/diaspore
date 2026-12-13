// Package config loads diaspore.yaml, which describes a whole run (CP13, ADR 0017).
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

// Version is the only config version this Diaspore reads.
const Version = 1

// Fault kinds.
const (
	FaultDelay     = "delay"
	FaultDrop      = "drop"
	FaultDuplicate = "duplicate"
	FaultCrash     = "crash"
	FaultPartition = "partition" // CP15, ADR 0026
)

// Checker names (design.md section 9).
const (
	CheckAckedWrites     = "acked-writes"
	CheckLinearizability = "linearizability"
)

// WorkloadKV is the only workload type (CP16).
const WorkloadKV = "kv"

// Config is one run, as written in diaspore.yaml. The seed is not part of it: it comes from the command line.
// The json tags are for the resolved config a .pappus holds (CP19).
type Config struct {
	Version  int       `json:"version"`
	Nodes    Nodes     `json:"nodes"`
	Network  Network   `json:"network"`
	Workload *Workload `json:"workload,omitempty"` // nil: no clients
	Faults   []Fault   `json:"faults,omitempty"`   // in the order written
	Checkers []string  `json:"checkers,omitempty"` // in the order written
	Run      Run       `json:"run"`

	// Dir is the directory the file was loaded from. Relative commands start there.
	Dir string `json:"-"`
}

// Nodes says how many florets to start and which program each one runs.
type Nodes struct {
	Count   int           `json:"count"`
	Command []string      `json:"command"`           // program, then its arguments
	Timeout time.Duration `json:"timeout,omitempty"` // real-time watchdog limit per reply; zero means floret.DefaultTimeout (ADR 0010)
}

// Network holds the simulated network's settings (CP6).
type Network struct {
	Delay Range `json:"delay"` // base delay of every message; 0s when left out
}

// Workload describes the seeded clients (CP16).
type Workload struct {
	Type    string `json:"type"`
	Clients int    `json:"clients"`
	Ops     int    `json:"ops"`
}

// Fault is one fault rule. Which fields are set depends on the kind.
type Fault struct {
	Fault        string     `json:"fault"`
	From         []string   `json:"from,omitempty"`          // delay, drop, duplicate: senders it matches; empty matches any
	To           []string   `json:"to,omitempty"`            // delay, drop, duplicate: targets it matches; empty matches any
	Amount       *Range     `json:"amount,omitempty"`        // delay
	Chance       *float64   `json:"chance,omitempty"`        // delay, drop, duplicate; delay defaults to always
	Every        *Range     `json:"every,omitempty"`         // crash, partition: quiet gap before each one
	RestartAfter *Range     `json:"restart_after,omitempty"` // crash
	Nodes        []string   `json:"nodes,omitempty"`         // crash: nodes it may pick; empty picks any
	HealAfter    *Range     `json:"heal_after,omitempty"`    // partition
	Groups       [][]string `json:"groups,omitempty"`        // partition; empty means a seeded split into two
}

type Run struct {
	Duration Duration `json:"duration"` // virtual time the run lasts
}

// NodeNames returns the node names n1, n2, ... in order.
func (c *Config) NodeNames() []string {
	out := make([]string, c.Nodes.Count)
	for i := range out {
		out[i] = fmt.Sprintf("n%d", i+1)
	}
	return out
}

// Argv returns the command for every node. A relative program path such as ./kvnode starts at Dir;
// a bare name such as node is left for the OS to find on PATH.
func (c *Config) Argv() []string {
	argv := append([]string(nil), c.Nodes.Command...)
	prog := argv[0]
	if !filepath.IsAbs(prog) && strings.ContainsAny(prog, `/\`) {
		argv[0] = filepath.Join(c.Dir, prog)
	}
	return argv
}

func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("config: %w", err)
	}
	c, err := Parse(data, path)
	if err != nil {
		return nil, err
	}
	dir, err := filepath.Abs(filepath.Dir(path))
	if err != nil {
		return nil, fmt.Errorf("config: %w", err)
	}
	c.Dir = dir
	return c, nil
}

// Parse checks a config. name is used only in error messages. Every problem found is returned at once,
// each as "name:line:col: field: what is wrong".
func Parse(data []byte, name string) (*Config, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var doc yaml.Node
	if err := dec.Decode(&doc); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("%s: the file is empty", name)
		}
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	var extra yaml.Node
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%s: only one YAML document is allowed", name)
	}

	d := &decoder{file: name}
	c := d.config(doc.Content[0])
	if len(d.errs) > 0 {
		return nil, errors.Join(d.errs...)
	}
	return c, nil
}
