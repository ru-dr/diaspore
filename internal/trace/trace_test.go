package trace

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/ru-dr/diaspore/internal/protocol"
)

var update = flag.Bool("update", false, "rewrite testdata/golden.jsonl")

func strp(s string) *string { return &s }

// writeSample writes a fixed run that touches every part of the format: init with stored state,
// a message with loose JSON and HTML characters, a timer, store keys out of order, and a crash.
func writeSample(t *testing.T, w *Writer) {
	t.Helper()
	v := protocol.Version
	steps := []func() error{
		func() error {
			init := protocol.NewInit("n1", []string{"n2"}, 7, 0, map[string]string{"z": "1", "a": "2"})
			return w.Step(1, 0, "n1", init, &protocol.Done{Type: protocol.TypeDone, Protocol: &v})
		},
		func() error {
			msg := protocol.NewMessage(1250, "c1", json.RawMessage(`{ "op" : "put", "key":"<a&b>" }`))
			return w.Step(2, 1250, "n1", msg, &protocol.Done{
				Type:  protocol.TypeDone,
				Send:  []protocol.Send{{To: "n2", Body: json.RawMessage("{\"op\":\n \"replicate\"}")}},
				Store: map[string]*string{"term": strp("3"), "applied": strp("9"), "gone": nil},
				Log:   []string{"put <a&b>"},
			})
		},
		func() error {
			return w.Step(3, 2000, "n1", protocol.NewTimer(2000, "election"), &protocol.Done{
				Type:      protocol.TypeDone,
				SetTimers: []protocol.SetTimer{{ID: "election", After: 500}},
			})
		},
		func() error { return w.Crash(4, 2100, "n1") },
	}
	for _, step := range steps {
		if err := step(); err != nil {
			t.Fatal(err)
		}
	}
}

// TestGolden pins the exact bytes. Every stored .pappus hash depends on them (ADR 0014).
func TestGolden(t *testing.T) {
	var buf bytes.Buffer
	w := New(&buf)
	writeSample(t, w)

	path := filepath.Join("testdata", "golden.jsonl")
	if *update {
		if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(buf.Bytes(), want) {
		t.Fatalf("trace bytes changed\ngot:\n%s\nwant:\n%s", buf.Bytes(), want)
	}
	sum := sha256.Sum256(want)
	if got := w.Sum(); got != hex.EncodeToString(sum[:]) {
		t.Fatalf("Sum() = %s, want sha256 of the bytes %x", got, sum)
	}
}

// TestFormat checks the rules in ADR 0014 directly, so a failure says which one broke.
func TestFormat(t *testing.T) {
	var buf bytes.Buffer
	writeSample(t, New(&buf))
	out := buf.String()

	for _, c := range []struct{ name, want string }{
		{"body compacted", `"body":{"op":"put","key":"<a&b>"}`},
		{"send body compacted", `"body":{"op":"replicate"}`},
		{"store keys sorted, delete is null", `"store":{"applied":"9","gone":null,"term":"3"}`},
		{"stored keys sorted", `"stored":{"a":"2","z":"1"}`},
		{"HTML not escaped", `"log":["put <a&b>"]`},
		{"kind comes first", `{"kind":"step","step":1,"time":0,"node":"n1","event":{"type":"init"`},
		{"crash has no event or reply", "{\"kind\":\"crash\",\"step\":4,\"time\":2100,\"node\":\"n1\"}\n"},
	} {
		if !bytes.Contains(buf.Bytes(), []byte(c.want)) {
			t.Errorf("%s: %s not found in\n%s", c.name, c.want, out)
		}
	}
	if bytes.Contains(buf.Bytes(), []byte("\r")) {
		t.Error("trace contains \\r")
	}
	if !bytes.HasSuffix(buf.Bytes(), []byte("\n")) {
		t.Error("trace does not end in \\n")
	}
}

// TestEveryLineParsesBack is a build-guide CP5 check.
func TestEveryLineParsesBack(t *testing.T) {
	var buf bytes.Buffer
	writeSample(t, New(&buf))
	sc := bufio.NewScanner(&buf)
	n := 0
	for sc.Scan() {
		n++
		var l Line
		if err := json.Unmarshal(sc.Bytes(), &l); err != nil {
			t.Fatalf("line %d does not parse: %v\n%s", n, err, sc.Bytes())
		}
		if l.Step != n || l.Kind == "" || l.Node != "n1" {
			t.Fatalf("line %d parsed to %+v", n, l)
		}
	}
	if n != 4 {
		t.Fatalf("want 4 lines, got %d", n)
	}
}

// TestCreateMatchesSha256sum: the hash equals the SHA-256 of the file on disk, which is what sha256sum prints.
func TestCreateMatchesSha256sum(t *testing.T) {
	path := filepath.Join(t.TempDir(), "trace.jsonl")
	w, err := Create(path)
	if err != nil {
		t.Fatal(err)
	}
	writeSample(t, w)
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	if w.Sum() != hex.EncodeToString(sum[:]) {
		t.Fatalf("Sum() = %s, file hashes to %x", w.Sum(), sum)
	}
	if len(w.Sum()) != 64 {
		t.Fatalf("Sum() has %d characters, want 64", len(w.Sum()))
	}
}

// TestSameInputSameHash: two writers given the same lines agree; one changed field changes the hash.
func TestSameInputSameHash(t *testing.T) {
	a, b := New(&bytes.Buffer{}), New(&bytes.Buffer{})
	writeSample(t, a)
	writeSample(t, b)
	if a.Sum() != b.Sum() {
		t.Fatal("same lines, different hashes")
	}
	c := New(&bytes.Buffer{})
	writeSample(t, c)
	if err := c.Crash(5, 2101, "n1"); err != nil {
		t.Fatal(err)
	}
	if c.Sum() == a.Sum() {
		t.Fatal("an extra line did not change the hash")
	}
}

// failWriter fails every write.
type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }

// TestFailedWriteSticks: after one failed write every later write fails too, so a broken trace stops the run.
func TestFailedWriteSticks(t *testing.T) {
	w := New(failWriter{})
	first := w.Crash(1, 0, "n1")
	if first == nil {
		t.Fatal("write to a failing writer should fail")
	}
	if err := w.Crash(2, 0, "n1"); !errors.Is(err, first) && err != first {
		t.Fatalf("second write = %v, want the first error %v", err, first)
	}
	if w.Err() == nil || w.Close() == nil {
		t.Fatal("Err and Close should report the failure")
	}
}

// TestLineNeedsKind: a line without a kind is refused.
func TestLineNeedsKind(t *testing.T) {
	if err := New(&bytes.Buffer{}).Write(Line{Step: 1}); err == nil {
		t.Fatal("a line with no kind should be refused")
	}
}
