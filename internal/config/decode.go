package config

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

// decoder walks the YAML tree by hand, so every error can name the line, the field, and what is allowed.
type decoder struct {
	file  string
	errs  []error
	count int // nodes.count once read, so fault rules can check node names
}

func (d *decoder) errf(n *yaml.Node, path, format string, args ...any) {
	d.errs = append(d.errs, fmt.Errorf("%s:%d:%d: %s: %s", d.file, n.Line, n.Column, path, fmt.Sprintf(format, args...)))
}

func deref(n *yaml.Node) *yaml.Node {
	for n != nil && n.Kind == yaml.AliasNode {
		n = n.Alias
	}
	return n
}

// fields checks that n is a mapping whose keys are all in allowed, each at most once, and returns them by key.
func (d *decoder) fields(n *yaml.Node, path string, allowed ...string) map[string]*yaml.Node {
	n = deref(n)
	if n.Kind != yaml.MappingNode {
		d.errf(n, path, "must be a mapping with %s", list(allowed))
		return nil
	}
	out := map[string]*yaml.Node{}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		key := k.Value
		switch {
		case !contains(allowed, key):
			d.errf(k, join(path, key), "unknown field; %s takes %s", name(path), list(allowed))
		case out[key] != nil:
			d.errf(k, join(path, key), "listed twice")
		default:
			out[key] = deref(v)
		}
	}
	return out
}

// need reports a missing required field on the mapping m was taken from.
func (d *decoder) need(m map[string]*yaml.Node, parent *yaml.Node, path, key string) *yaml.Node {
	if v := m[key]; v != nil {
		return v
	}
	d.errf(deref(parent), join(path, key), "is required")
	return nil
}

func (d *decoder) config(root *yaml.Node) *Config {
	c := &Config{}
	m := d.fields(root, "", "version", "nodes", "network", "workload", "faults", "checkers", "run")
	if m == nil {
		return c
	}
	if v := d.need(m, root, "", "version"); v != nil {
		var ok bool
		if c.Version, ok = d.integer(v, "version"); ok && c.Version != Version {
			d.errf(v, "version", "is %d; this Diaspore reads version %d", c.Version, Version)
		}
	}
	if v := d.need(m, root, "", "nodes"); v != nil {
		c.Nodes = d.nodes(v)
		d.count = c.Nodes.Count
	}
	if v := m["network"]; v != nil {
		c.Network = d.network(v)
	}
	if v := m["workload"]; v != nil {
		c.Workload = d.workload(v)
	}
	if v := m["faults"]; v != nil {
		c.Faults = d.faults(v)
	}
	if v := m["checkers"]; v != nil {
		c.Checkers = d.checkers(v)
		if len(c.Checkers) > 0 && m["workload"] == nil {
			d.errf(v, "checkers", "need a workload, since they read the client history")
		}
	}
	if v := d.need(m, root, "", "run"); v != nil {
		c.Run = d.run(v)
	}
	return c
}

func (d *decoder) network(n *yaml.Node) Network {
	var out Network
	m := d.fields(n, "network", "delay")
	if m == nil {
		return out
	}
	if v := m["delay"]; v != nil {
		if r := d.rangeOf(v, "network.delay", false); r != nil {
			out.Delay = *r
		}
	}
	return out
}

func (d *decoder) nodes(n *yaml.Node) Nodes {
	var out Nodes
	m := d.fields(n, "nodes", "count", "command", "timeout")
	if m == nil {
		return out
	}
	if v := d.need(m, n, "nodes", "count"); v != nil {
		var ok bool
		if out.Count, ok = d.integer(v, "nodes.count"); ok && out.Count < 1 {
			d.errf(v, "nodes.count", "must be at least 1")
		}
	}
	if v := d.need(m, n, "nodes", "command"); v != nil {
		out.Command = d.command(v)
	}
	if v := m["timeout"]; v != nil {
		out.Timeout = d.timeout(v, "nodes.timeout")
	}
	return out
}

// timeout reads a real-time limit such as 10s. It is real time, so unlike virtual durations it may be fractional.
func (d *decoder) timeout(n *yaml.Node, path string) time.Duration {
	if n.Kind == yaml.ScalarNode {
		if v, err := time.ParseDuration(n.Value); err == nil && v > 0 && strings.TrimSpace(n.Value) == n.Value {
			return v
		}
	}
	d.errf(n, path, "%q is not a timeout; write a real-time duration above 0, like 10s or 500ms", n.Value)
	return 0
}

// command accepts one string, the program, or a list: the program and then its arguments.
// A single string is never split on spaces, so a path with spaces works.
func (d *decoder) command(n *yaml.Node) []string {
	const path = "nodes.command"
	var out []string
	switch n.Kind {
	case yaml.ScalarNode:
		out = []string{d.str(n, path)}
	case yaml.SequenceNode:
		for i, item := range n.Content {
			out = append(out, d.str(deref(item), fmt.Sprintf("%s[%d]", path, i)))
		}
	default:
		d.errf(n, path, "must be a program, like ./kvnode, or a list, like [node, ring.js]")
		return nil
	}
	if len(out) == 0 || out[0] == "" {
		d.errf(n, path, "names no program")
	}
	return out
}

func (d *decoder) workload(n *yaml.Node) *Workload {
	w := &Workload{}
	m := d.fields(n, "workload", "type", "clients", "ops")
	if m == nil {
		return w
	}
	if v := d.need(m, n, "workload", "type"); v != nil {
		if w.Type = d.str(v, "workload.type"); w.Type != WorkloadKV && w.Type != "" {
			d.errf(v, "workload.type", "%q is not a workload; the only type is %s", w.Type, WorkloadKV)
		}
	}
	for _, f := range []struct {
		key string
		dst *int
	}{{"clients", &w.Clients}, {"ops", &w.Ops}} {
		if v := d.need(m, n, "workload", f.key); v != nil {
			var ok bool
			if *f.dst, ok = d.integer(v, "workload."+f.key); ok && *f.dst < 1 {
				d.errf(v, "workload."+f.key, "must be at least 1")
			}
		}
	}
	return w
}

// faultFields lists the fields each fault kind takes, besides fault itself.
var faultFields = map[string][]string{
	FaultDelay:     {"amount", "chance", "from", "to"},
	FaultDrop:      {"chance", "from", "to"},
	FaultDuplicate: {"chance", "from", "to"},
	FaultCrash:     {"every", "restart_after", "nodes"},
	FaultPartition: {"every", "heal_after", "groups"},
}

var faultKinds = []string{FaultDelay, FaultDrop, FaultDuplicate, FaultCrash, FaultPartition}

func (d *decoder) faults(n *yaml.Node) []Fault {
	if n.Kind != yaml.SequenceNode {
		d.errf(n, "faults", "must be a list of rules, each starting with - fault:")
		return nil
	}
	out := make([]Fault, 0, len(n.Content))
	for i, item := range n.Content {
		item = deref(item)
		path := fmt.Sprintf("faults[%d]", i)
		// Read the kind first, so the error for a bad field can say what this kind takes.
		kind := ""
		if item.Kind == yaml.MappingNode {
			for j := 0; j+1 < len(item.Content); j += 2 {
				if item.Content[j].Value == "fault" {
					v := deref(item.Content[j+1])
					if kind = d.str(v, path+".fault"); kind == "" {
						if v.Tag == "!!str" {
							d.errf(v, path+".fault", "is empty; use %s", list(faultKinds))
						}
						continue
					}
					if _, ok := faultFields[kind]; !ok {
						d.errf(item.Content[j+1], path+".fault", "%q is not a fault; use %s", kind, list(faultKinds))
						kind = ""
					}
				}
			}
		}
		allowed := append([]string{"fault"}, faultFields[kind]...)
		if kind == "" {
			// Unknown or missing kind: accept any field name, so only the kind is reported.
			for _, fs := range faultFields {
				allowed = append(allowed, fs...)
			}
		}
		m := d.fields(item, path, allowed...)
		if m == nil {
			continue
		}
		if m["fault"] == nil {
			d.errf(item, path+".fault", "is required; use %s", list(faultKinds))
			continue
		}
		if kind == "" {
			continue
		}
		f := Fault{Fault: kind}
		switch kind {
		case FaultDelay:
			if v := d.need(m, item, path, "amount"); v != nil {
				f.Amount = d.rangeOf(v, path+".amount", false)
			}
			if v := m["chance"]; v != nil {
				f.Chance = d.chance(v, path+".chance")
			}
		case FaultDrop, FaultDuplicate:
			if v := d.need(m, item, path, "chance"); v != nil {
				f.Chance = d.chance(v, path+".chance")
			}
		}
		switch kind {
		case FaultDelay, FaultDrop, FaultDuplicate:
			if v := m["from"]; v != nil {
				f.From = d.nodeNames(v, path+".from")
			}
			if v := m["to"]; v != nil {
				f.To = d.nodeNames(v, path+".to")
			}
		case FaultCrash:
			if v := d.need(m, item, path, "every"); v != nil {
				f.Every = d.rangeOf(v, path+".every", true)
			}
			if v := d.need(m, item, path, "restart_after"); v != nil {
				f.RestartAfter = d.rangeOf(v, path+".restart_after", false)
			}
			if v := m["nodes"]; v != nil {
				f.Nodes = d.nodeNames(v, path+".nodes")
			}
		case FaultPartition:
			if v := d.need(m, item, path, "every"); v != nil {
				f.Every = d.rangeOf(v, path+".every", true)
			}
			if v := d.need(m, item, path, "heal_after"); v != nil {
				f.HealAfter = d.rangeOf(v, path+".heal_after", true)
			}
			if v := m["groups"]; v != nil {
				f.Groups = d.groups(v, path+".groups")
			} else if d.count == 1 {
				d.errf(item, path, "a partition needs at least 2 nodes")
			}
		}
		out = append(out, f)
	}
	return out
}

// nodeNames reads one node name or a list of them, each one of n1 to nN.
func (d *decoder) nodeNames(n *yaml.Node, path string) []string {
	items := []*yaml.Node{n}
	if n.Kind == yaml.SequenceNode {
		items = n.Content
	}
	if len(items) == 0 {
		d.errf(n, path, "is empty; leave it out to match any node")
		return nil
	}
	var out []string
	for i, item := range items {
		item = deref(item)
		p := path
		if n.Kind == yaml.SequenceNode {
			p = fmt.Sprintf("%s[%d]", path, i)
		}
		name := d.str(item, p)
		if name == "" {
			continue
		}
		if d.count > 0 && !validNode(name, d.count) {
			d.errf(item, p, "%q is not a node; nodes are n1 to n%d", name, d.count)
			continue
		}
		out = append(out, name)
	}
	return out
}

// groups reads a partition's groups: at least two lists of node names, with no node in two groups.
func (d *decoder) groups(n *yaml.Node, path string) [][]string {
	if n.Kind != yaml.SequenceNode || len(n.Content) < 2 {
		d.errf(n, path, "must list at least two groups, like [[n1], [n2, n3]]")
		return nil
	}
	seen := map[string]bool{}
	var out [][]string
	for i, g := range n.Content {
		g = deref(g)
		p := fmt.Sprintf("%s[%d]", path, i)
		names := d.nodeNames(g, p)
		for _, name := range names {
			if seen[name] {
				d.errf(g, p, "%s is listed more than once across the groups", name)
			}
			seen[name] = true
		}
		out = append(out, names)
	}
	return out
}

func validNode(name string, count int) bool {
	for i := 1; i <= count; i++ {
		if name == fmt.Sprintf("n%d", i) {
			return true
		}
	}
	return false
}

var checkerNames = []string{CheckAckedWrites, CheckLinearizability}

func (d *decoder) checkers(n *yaml.Node) []string {
	if n.Kind != yaml.SequenceNode {
		d.errf(n, "checkers", "must be a list, like [%s]", CheckAckedWrites)
		return nil
	}
	var out []string
	for i, item := range n.Content {
		item = deref(item)
		path := fmt.Sprintf("checkers[%d]", i)
		c := d.str(item, path)
		switch {
		case !contains(checkerNames, c):
			d.errf(item, path, "%q is not a checker; use %s", c, list(checkerNames))
		case contains(out, c):
			d.errf(item, path, "%s is listed twice", c)
		default:
			out = append(out, c)
		}
	}
	return out
}

func (d *decoder) run(n *yaml.Node) Run {
	var out Run
	m := d.fields(n, "run", "duration")
	if m == nil {
		return out
	}
	if v := d.need(m, n, "run", "duration"); v != nil {
		if dur, ok := d.duration(v, "run.duration"); ok {
			if dur == 0 {
				d.errf(v, "run.duration", "must be more than 0")
			}
			out.Duration = dur
		}
	}
	return out
}

// str reads a string. Numbers and booleans are refused, so "yes" or 1 never turns into a name by accident.
func (d *decoder) str(n *yaml.Node, path string) string {
	if n.Kind != yaml.ScalarNode || n.Tag != "!!str" {
		d.errf(n, path, "must be text")
		return ""
	}
	return n.Value
}

func (d *decoder) integer(n *yaml.Node, path string) (int, bool) {
	if n.Kind == yaml.ScalarNode && n.Tag == "!!int" {
		if v, err := strconv.Atoi(n.Value); err == nil {
			return v, true
		}
	}
	d.errf(n, path, "must be a whole number, got %q", n.Value)
	return 0, false
}

// chance reads a probability from 0 to 1, such as 0.02.
func (d *decoder) chance(n *yaml.Node, path string) *float64 {
	if n.Kind == yaml.ScalarNode && (n.Tag == "!!float" || n.Tag == "!!int") {
		v, err := strconv.ParseFloat(n.Value, 64)
		if err == nil && v >= 0 && v <= 1 {
			return &v
		}
	}
	d.errf(n, path, "must be a number from 0 to 1, like 0.02 for 2%%, got %q", n.Value)
	return nil
}

func (d *decoder) duration(n *yaml.Node, path string) (Duration, bool) {
	if n.Kind != yaml.ScalarNode {
		d.errf(n, path, "must be a duration, like 120s")
		return 0, false
	}
	v, err := ParseDuration(n.Value)
	if err != nil {
		d.errf(n, path, "%v", err)
		return 0, false
	}
	return v, true
}

func (d *decoder) rangeOf(n *yaml.Node, path string, positive bool) *Range {
	if n.Kind != yaml.ScalarNode {
		d.errf(n, path, "must be a duration like 5s, or a range like 1ms-50ms")
		return nil
	}
	r, err := ParseRange(n.Value)
	if err != nil {
		d.errf(n, path, "%v", err)
		return nil
	}
	if positive && r.Min == 0 {
		d.errf(n, path, "must start above 0")
		return nil
	}
	return &r
}

func contains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}

func join(path, key string) string {
	if path == "" {
		return key
	}
	return path + "." + key
}

// name is how an error refers to a mapping: its path, or "the file" at the top.
func name(path string) string {
	if path == "" {
		return "the file"
	}
	return path
}

func list(names []string) string {
	switch len(names) {
	case 0:
		return "nothing"
	case 1:
		return names[0]
	case 2:
		return names[0] + " or " + names[1]
	}
	return strings.Join(names[:len(names)-1], ", ") + ", or " + names[len(names)-1]
}
