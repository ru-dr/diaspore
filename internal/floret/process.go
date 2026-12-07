// Package floret starts one floret process and talks to it over stdin and stdout (CP8).
package floret

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ru-dr/diaspore/internal/protocol"
)

// MaxLine is the longest reply line Diaspore accepts, in bytes.
const MaxLine = 1 << 20

// closeGrace is how long a floret gets to exit on its own before it is killed.
const closeGrace = 2 * time.Second

// tailLines is how many stderr lines are kept for error messages.
const tailLines = 20

// DefaultTimeout is how long the watchdog waits for a reply, in real time (ADR 0010).
const DefaultTimeout = 10 * time.Second

// Config says how to start one floret.
type Config struct {
	Name    string        // node name, used in error messages
	Command []string      // program and its arguments
	Dir     string        // working directory; empty means the current one
	Stderr  io.Writer     // where the floret's stderr is copied; nil keeps only the tail
	Timeout time.Duration // watchdog limit per reply; zero means DefaultTimeout
}

// Process is one running floret. It owns the OS process and all three pipes.
type Process struct {
	name      string
	command   string
	cmd       *exec.Cmd
	stdin     io.WriteCloser
	stdout    *os.File
	in        *bufio.Writer
	out       *bufio.Reader
	tail      *tail
	timeout   time.Duration // watchdog limit per reply
	exited    chan struct{} // closed once the process has exited and been reaped
	waitErr   error         // result of cmd.Wait, valid after exited is closed
	closeOnce sync.Once
}

// Error is a floret failure with enough context to debug it.
type Error struct {
	Node     string
	Command  string
	Reason   string
	ExitCode int    // -1 when the floret is still running or the code is unknown
	Stderr   string // last lines the floret wrote to stderr
	Hang     bool   // true when the watchdog gave up; machine speed can change whether this happens
}

// Error formats the failure as PROTOCOL.md section 8 describes.
func (e *Error) Error() string {
	msg := fmt.Sprintf("floret %s (%s): %s", e.Node, e.Command, e.Reason)
	if e.ExitCode >= 0 {
		msg += fmt.Sprintf(" (exit code %d)", e.ExitCode)
	}
	if e.Stderr != "" {
		msg += "\nlast stderr lines:\n" + e.Stderr
	}
	return msg
}

// Start launches the floret and connects its pipes.
func Start(cfg Config) (*Process, error) {
	if len(cfg.Command) == 0 {
		return nil, errors.New("floret: empty command")
	}
	cmd := exec.Command(cfg.Command[0], cfg.Command[1:]...)
	cmd.Dir = cfg.Dir

	// stderr goes to the caller's writer and to an in-memory tail for error messages.
	t := newTail(tailLines)
	if cfg.Stderr != nil {
		cmd.Stderr = io.MultiWriter(cfg.Stderr, t)
	} else {
		cmd.Stderr = t
	}

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("floret %s: stdin pipe: %w", cfg.Name, err)
	}
	// Our own pipe for stdout, so Wait never closes it before the last reply is read.
	stdoutR, stdoutW, err := os.Pipe()
	if err != nil {
		return nil, fmt.Errorf("floret %s: stdout pipe: %w", cfg.Name, err)
	}
	cmd.Stdout = stdoutW

	command := strings.Join(cfg.Command, " ")
	if err := cmd.Start(); err != nil {
		stdoutR.Close()
		stdoutW.Close()
		return nil, &Error{Node: cfg.Name, Command: command, Reason: "could not start: " + err.Error(), ExitCode: -1}
	}
	// The child holds its own copy of the write end; closing ours lets us see EOF when it exits.
	stdoutW.Close()

	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	p := &Process{
		name:    cfg.Name,
		command: command,
		cmd:     cmd,
		stdin:   stdin,
		stdout:  stdoutR,
		in:      bufio.NewWriter(stdin),
		out:     bufio.NewReader(stdoutR),
		tail:    t,
		timeout: timeout,
		exited:  make(chan struct{}),
	}
	// Reap the process in the background so an exit is noticed without blocking a read.
	go func() {
		p.waitErr = cmd.Wait()
		close(p.exited)
	}()
	return p, nil
}

// SendInit sends init and checks that the reply speaks this Diaspore's protocol version.
func (p *Process) SendInit(init protocol.Init) (*protocol.Done, error) {
	done, err := p.Send(init)
	if err != nil {
		return nil, err
	}
	if done.Protocol == nil {
		return nil, p.fail("reply to init has no protocol field")
	}
	if *done.Protocol != protocol.Version {
		return nil, p.fail(fmt.Sprintf("replied with protocol %d; this Diaspore speaks protocol %d", *done.Protocol, protocol.Version))
	}
	return done, nil
}

// Send writes one event line and returns the floret's one reply, or gives up after the watchdog limit.
func (p *Process) Send(event any) (*protocol.Done, error) {
	line, err := json.Marshal(event)
	if err != nil {
		return nil, fmt.Errorf("floret %s: encode event: %w", p.name, err)
	}

	// The watchdog only decides when to give up: it kills a silent floret and never touches virtual time.
	var timedOut atomic.Bool
	watchdog := time.AfterFunc(p.timeout, func() {
		timedOut.Store(true)
		p.cmd.Process.Kill()
	})
	reply, err := p.exchange(line)
	watchdog.Stop()
	if timedOut.Load() {
		return nil, p.hangError()
	}
	if err != nil {
		return nil, err
	}
	done, err := protocol.DecodeReply(reply)
	if err != nil {
		return nil, p.fail(err.Error())
	}
	return done, nil
}

// exchange writes one event line and reads one reply line.
func (p *Process) exchange(line []byte) ([]byte, error) {
	if _, err := p.in.Write(append(line, '\n')); err != nil {
		return nil, p.exitError("receiving an event")
	}
	if err := p.in.Flush(); err != nil {
		return nil, p.exitError("receiving an event")
	}
	return p.readLine()
}

// hangError reports a floret the watchdog killed for not replying in time.
func (p *Process) hangError() error {
	<-p.exited
	return &Error{
		Node:     p.name,
		Command:  p.command,
		Reason:   fmt.Sprintf("no reply within %v of real time", p.timeout),
		ExitCode: -1,
		Stderr:   p.tail.String(),
		Hang:     true,
	}
}

// readLine reads exactly one reply line, refusing anything longer than MaxLine.
func (p *Process) readLine() ([]byte, error) {
	var line []byte
	for {
		chunk, err := p.out.ReadSlice('\n')
		line = append(line, chunk...)
		if len(line) > MaxLine+2 {
			return nil, p.fail(fmt.Sprintf("reply is longer than %d bytes", MaxLine))
		}
		if err == nil {
			break
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		return nil, p.exitError("waiting for a reply")
	}
	return bytes.TrimRight(line, "\r\n"), nil
}

// fail reports a protocol break by a floret that is still running.
func (p *Process) fail(reason string) error {
	return &Error{Node: p.name, Command: p.command, Reason: reason, ExitCode: -1, Stderr: p.tail.String()}
}

// exitError reports a floret that stopped talking, after giving it a moment to exit.
func (p *Process) exitError(doing string) error {
	select {
	case <-p.exited:
		return &Error{Node: p.name, Command: p.command, Reason: "exited while " + doing, ExitCode: exitCode(p.waitErr), Stderr: p.tail.String()}
	case <-time.After(closeGrace):
		p.Kill()
		return &Error{Node: p.name, Command: p.command, Reason: "closed its output while " + doing + " and was killed", ExitCode: -1, Stderr: p.tail.String()}
	}
}

// Close shuts stdin, waits up to closeGrace for the floret to exit, then kills it.
func (p *Process) Close() error {
	p.closePipes()
	select {
	case <-p.exited:
	case <-time.After(closeGrace):
		p.cmd.Process.Kill()
		<-p.exited
	}
	return nil
}

// Kill stops the floret at once, the way a crash does.
func (p *Process) Kill() error {
	err := p.cmd.Process.Kill()
	<-p.exited
	p.closePipes()
	if errors.Is(err, os.ErrProcessDone) {
		return nil
	}
	return err
}

// Exited reports whether the floret process has exited.
func (p *Process) Exited() bool {
	select {
	case <-p.exited:
		return true
	default:
		return false
	}
}

// closePipes closes stdin and our end of stdout exactly once.
func (p *Process) closePipes() {
	p.closeOnce.Do(func() {
		p.stdin.Close()
		p.stdout.Close()
	})
}

// exitCode turns the result of cmd.Wait into an exit code, or -1 when there is none.
func exitCode(err error) int {
	if err == nil {
		return 0
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode()
	}
	return -1
}

// tail keeps the last n lines written to it. It is written by exec's copy goroutine.
type tail struct {
	mu      sync.Mutex
	n       int
	lines   []string
	partial []byte
}

// newTail returns a tail that keeps n lines.
func newTail(n int) *tail {
	return &tail{n: n}
}

// Write splits incoming bytes into lines and keeps only the newest n.
func (t *tail) Write(b []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.partial = append(t.partial, b...)
	for {
		i := bytes.IndexByte(t.partial, '\n')
		if i < 0 {
			break
		}
		t.add(string(bytes.TrimRight(t.partial[:i], "\r")))
		t.partial = t.partial[i+1:]
	}
	// A floret that never ends its line should not grow this without bound.
	if len(t.partial) > 4096 {
		t.add(string(t.partial))
		t.partial = nil
	}
	return len(b), nil
}

// add appends one line and drops the oldest past n.
func (t *tail) add(line string) {
	t.lines = append(t.lines, line)
	if len(t.lines) > t.n {
		t.lines = t.lines[len(t.lines)-t.n:]
	}
}

// String returns the kept lines, including an unfinished last line.
func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	lines := append([]string{}, t.lines...)
	if len(t.partial) > 0 {
		lines = append(lines, string(t.partial))
	}
	return strings.Join(lines, "\n")
}
