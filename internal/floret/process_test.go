package floret

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/ru-dr/diaspore/internal/protocol"
)

// bin holds the paths of the test florets built in TestMain.
var bin = map[string]string{}

// TestMain builds the raw test florets in testdata once, then runs the tests.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "diaspore-florets")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	for _, name := range []string{"echo", "garbage"} {
		out := filepath.Join(dir, name)
		if runtime.GOOS == "windows" {
			out += ".exe"
		}
		build := exec.Command("go", "build", "-o", out, filepath.Join("..", "..", "testdata", name))
		if msg, err := build.CombinedOutput(); err != nil {
			fmt.Fprintf(os.Stderr, "building %s: %v\n%s", name, err, msg)
			os.Exit(1)
		}
		bin[name] = out
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// start launches a test floret and stops it when the test ends.
func start(t *testing.T, name string, args ...string) *Process {
	t.Helper()
	p, err := Start(Config{Name: "n1", Command: append([]string{bin[name]}, args...)})
	if err != nil {
		t.Fatalf("start %s: %v", name, err)
	}
	t.Cleanup(func() { p.Kill() })
	return p
}

// sampleInit is the init event every test sends first.
func sampleInit() protocol.Init {
	return protocol.NewInit("n1", []string{"n2", "n3"}, 918273, 0, nil)
}

func floretError(t *testing.T, err error) *Error {
	t.Helper()
	var fe *Error
	if !errors.As(err, &fe) {
		t.Fatalf("want *floret.Error, got %T: %v", err, err)
	}
	return fe
}

// TestEchoAnswersInit is the build guide's first test: a raw Go floret answers init.
func TestEchoAnswersInit(t *testing.T) {
	p := start(t, "echo")
	done, err := p.SendInit(sampleInit())
	if err != nil {
		t.Fatalf("SendInit: %v", err)
	}
	if done.Protocol == nil || *done.Protocol != protocol.Version {
		t.Fatalf("reply protocol = %v, want %d", done.Protocol, protocol.Version)
	}
	// A message after init gets one reply too.
	msg := protocol.NewMessage(1250, "c1", json.RawMessage(`{"op":"put","key":"x","value":5}`))
	if _, err := p.Send(msg); err != nil {
		t.Fatalf("Send message: %v", err)
	}
	if err := p.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if !p.Exited() {
		t.Fatal("floret still running after Close")
	}
}

// TestGarbageGivesClearError: a reply that is not JSON names the floret and the problem.
func TestGarbageGivesClearError(t *testing.T) {
	p := start(t, "garbage", "-mode", "junk")
	_, err := p.SendInit(sampleInit())
	fe := floretError(t, err)
	if fe.Node != "n1" || !strings.Contains(fe.Reason, "invalid reply") {
		t.Fatalf("unclear error: %v", err)
	}
}

// TestEarlyExitGivesClearError: a floret that quits reports its exit code and stderr.
func TestEarlyExitGivesClearError(t *testing.T) {
	var stderr bytes.Buffer
	p, err := Start(Config{Name: "n1", Command: []string{bin["garbage"], "-mode", "exit"}, Stderr: &stderr})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.Kill() })
	_, err = p.SendInit(sampleInit())
	fe := floretError(t, err)
	if !strings.Contains(fe.Reason, "exited") || fe.ExitCode != 3 {
		t.Fatalf("want an exit error with code 3, got: %v", err)
	}
	if !strings.Contains(fe.Stderr, "giving up") {
		t.Fatalf("error should carry the floret's stderr, got: %q", fe.Stderr)
	}
	// The caller's writer gets the full stderr too.
	if !strings.Contains(stderr.String(), "giving up") {
		t.Fatalf("stderr was not copied to the caller, got: %q", stderr.String())
	}
}

// TestReplyTooLong: a line over MaxLine is refused instead of read into memory.
func TestReplyTooLong(t *testing.T) {
	p := start(t, "garbage", "-mode", "long")
	_, err := p.SendInit(sampleInit())
	fe := floretError(t, err)
	if !strings.Contains(fe.Reason, "longer than") {
		t.Fatalf("want a too-long error, got: %v", err)
	}
}

// TestProtocolMismatch: an init reply with another version is refused (ADR 0007).
func TestProtocolMismatch(t *testing.T) {
	p := start(t, "echo", "-protocol", "2")
	_, err := p.SendInit(sampleInit())
	fe := floretError(t, err)
	if !strings.Contains(fe.Reason, "protocol 2") {
		t.Fatalf("want a mismatch error naming protocol 2, got: %v", err)
	}
}

// TestMissingProtocol: an init reply without the protocol field is refused.
func TestMissingProtocol(t *testing.T) {
	p := start(t, "echo", "-protocol", "0")
	_, err := p.SendInit(sampleInit())
	fe := floretError(t, err)
	if !strings.Contains(fe.Reason, "no protocol field") {
		t.Fatalf("want a missing-protocol error, got: %v", err)
	}
}

// signal is an event type protocol v1 does not have.
type signal struct {
	Type string `json:"type"`
	Time int    `json:"time"`
}

func (signal) EventType() string { return "signal" }

// TestUnknownEventMakesFloretExit: rule 9, seen from Diaspore's side.
func TestUnknownEventMakesFloretExit(t *testing.T) {
	p := start(t, "echo")
	if _, err := p.SendInit(sampleInit()); err != nil {
		t.Fatal(err)
	}
	_, err := p.Send(signal{Type: "signal", Time: 5})
	fe := floretError(t, err)
	if fe.ExitCode != 2 || !strings.Contains(fe.Stderr, "unknown event type") {
		t.Fatalf("want exit code 2 and a stderr line, got: %v", err)
	}
}

// TestKillStopsFloret: Kill ends the process at once, and later sends fail cleanly.
func TestKillStopsFloret(t *testing.T) {
	p := start(t, "echo")
	if _, err := p.SendInit(sampleInit()); err != nil {
		t.Fatal(err)
	}
	if err := p.Kill(); err != nil {
		t.Fatalf("Kill: %v", err)
	}
	if !p.Exited() {
		t.Fatal("floret still running after Kill")
	}
	if _, err := p.Send(protocol.NewTimer(10, "election")); err == nil {
		t.Fatal("Send after Kill should fail")
	}
}

// TestWatchdogStopsSilentFloret is CP9's third test: a floret that never replies trips the watchdog.
func TestWatchdogStopsSilentFloret(t *testing.T) {
	p, err := Start(Config{Name: "n1", Command: []string{bin["garbage"], "-mode", "silent"}, Timeout: 200 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.Kill() })
	_, err = p.SendInit(sampleInit())
	fe := floretError(t, err)
	if !fe.Hang || !strings.Contains(fe.Reason, "no reply within 200ms") {
		t.Fatalf("want a hang error naming the limit, got: %v", err)
	}
	if !p.Exited() {
		t.Fatal("the watchdog should have stopped the floret")
	}
}

// TestDefaultTimeout: a zero Timeout means the 10 second default.
func TestDefaultTimeout(t *testing.T) {
	p := start(t, "echo")
	if p.timeout != DefaultTimeout {
		t.Fatalf("timeout = %v, want %v", p.timeout, DefaultTimeout)
	}
}

// TestTailKeepsLastLines: only the newest complete lines are kept, plus any unfinished one.
func TestTailKeepsLastLines(t *testing.T) {
	tl := newTail(2)
	tl.Write([]byte("one\ntwo\nthr"))
	tl.Write([]byte("ee\nfour"))
	if got, want := tl.String(), "two\nthree\nfour"; got != want {
		t.Fatalf("tail = %q, want %q", got, want)
	}
}
