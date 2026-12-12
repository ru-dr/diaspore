// Package trace writes a run's trace.jsonl and hashes it as it goes (CP5, ADR 0014).
package trace

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"

	"github.com/ru-dr/diaspore/internal/protocol"
	"github.com/ru-dr/diaspore/internal/vtime"
)

// Line kinds. CP6 and CP14 add their own, such as a dropped message, through the same Writer.
const (
	KindStep      = "step"      // one event Diaspore sent to a floret and the reply it got back
	KindCrash     = "crash"     // Diaspore killed a running floret; it has no event or reply
	KindDelay     = "delay"     // a fault rule delayed a message (CP14)
	KindDrop      = "drop"      // a fault rule dropped a message (CP14)
	KindDuplicate = "duplicate" // a fault rule sent an extra copy of a message (CP14)
	KindLost      = "lost"      // a message reached a node that was down (ADR 0010)
	KindCut       = "cut"       // a partition stopped a message between groups (CP15)
	KindPartition = "partition" // a partition rule split the nodes into groups (CP15)
	KindHeal      = "heal"      // that partition ended (CP15)
)

// Line is one line of trace.jsonl. Its field order is part of the trace format: changing it needs a new ADR.
// Message lines (delay, drop, duplicate, lost, cut) name the target in Node and fill From and Body.
// Fault lines also give the rule's index in the config, and delay and duplicate lines give the arrival time.
// Partition and heal lines have no node; they give the rule and the groups (ADR 0026).
// Event is any, not protocol.Event, so a trace line can be decoded back.
type Line struct {
	Kind   string          `json:"kind"`
	Step   int             `json:"step"`
	Time   vtime.Time      `json:"time"`
	Node   string          `json:"node"`
	From   string          `json:"from,omitempty"`
	Rule   *int            `json:"rule,omitempty"`
	Arrive *vtime.Time     `json:"arrive,omitempty"`
	Body   json.RawMessage `json:"body,omitempty"`
	Event  any             `json:"event,omitempty"`
	Reply  *protocol.Done  `json:"reply,omitempty"`
	Groups [][]string      `json:"groups,omitempty"`
}

// Writer writes trace lines and hashes every byte it writes, so the file is never read back.
// After a failed write it refuses every later write with the same error.
type Writer struct {
	out    io.Writer // the destination and the hasher together
	hasher hash.Hash
	buf    *bufio.Writer // set when the Writer owns a file
	file   *os.File
	line   bytes.Buffer
	enc    *json.Encoder
	err    error
}

// New returns a Writer that writes the trace to w. Pass io.Discard to keep only the hash.
func New(w io.Writer) *Writer {
	t := &Writer{hasher: sha256.New()}
	t.out = io.MultiWriter(w, t.hasher)
	t.enc = json.NewEncoder(&t.line)
	t.enc.SetEscapeHTML(false)
	return t
}

// Create makes the trace file at path, replacing any file already there. Close it to flush it.
func Create(path string) (*Writer, error) {
	f, err := os.Create(path)
	if err != nil {
		return nil, fmt.Errorf("trace: %w", err)
	}
	buf := bufio.NewWriter(f)
	t := New(buf)
	t.buf, t.file = buf, f
	return t, nil
}

// Step writes the line for one event sent to node at time t and the reply it got back.
func (t *Writer) Step(step int, at vtime.Time, node string, event protocol.Event, reply *protocol.Done) error {
	return t.Write(Line{Kind: KindStep, Step: step, Time: at, Node: node, Event: event, Reply: reply})
}

// Crash writes the line for a floret Diaspore killed at time t.
func (t *Writer) Crash(step int, at vtime.Time, node string) error {
	return t.Write(Line{Kind: KindCrash, Step: step, Time: at, Node: node})
}

// Write encodes one line, ending in "\n" on every OS, and writes it whole.
func (t *Writer) Write(l Line) error {
	if t.err != nil {
		return t.err
	}
	if l.Kind == "" {
		return errors.New("trace: line has no kind")
	}
	t.line.Reset()
	if err := t.enc.Encode(l); err != nil {
		t.err = fmt.Errorf("trace: step %d: %w", l.Step, err)
		return t.err
	}
	if _, err := t.out.Write(t.line.Bytes()); err != nil {
		t.err = fmt.Errorf("trace: step %d: %w", l.Step, err)
		return t.err
	}
	return nil
}

// Sum returns the SHA-256 of every byte written so far as 64 lowercase hex characters.
// It equals `sha256sum trace.jsonl` once the file is closed.
func (t *Writer) Sum() string {
	return hex.EncodeToString(t.hasher.Sum(nil))
}

func (t *Writer) Err() error {
	return t.err
}

// Close flushes and closes the file a Writer from Create owns. For a Writer from New it only reports Err.
func (t *Writer) Close() error {
	if t.file == nil {
		return t.err
	}
	ferr := t.buf.Flush()
	cerr := t.file.Close()
	t.file = nil
	switch {
	case t.err != nil:
		return t.err
	case ferr != nil:
		t.err = fmt.Errorf("trace: %w", ferr)
	case cerr != nil:
		t.err = fmt.Errorf("trace: %w", cerr)
	}
	return t.err
}
