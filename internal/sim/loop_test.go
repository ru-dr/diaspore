package sim

import (
	"errors"
	"testing"
)

// TestLoopPingPong has two fake florets bounce a message ten times.
// The final time must equal the sum of the delays.
func TestLoopPingPong(t *testing.T) {
	delays := []Time{3, 1, 4, 1, 5, 9, 2, 6, 5, 3}
	var sum Time
	for _, d := range delays {
		sum += d
	}

	s := New(1_000_000)
	if err := s.Schedule(NewMessage(0, "n1", "n2", `{"op":"ping"}`)); err != nil {
		t.Fatal(err)
	}

	var got []string
	hops := 0
	res, err := s.Run(func(s *Sim, ev Event) error {
		got = append(got, ev.Node)
		if hops == len(delays) {
			return nil
		}
		next := NewMessage(s.Now()+delays[hops], ev.Message.From, ev.Node, `{"op":"ping"}`)
		hops++
		return s.Schedule(next)
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	want := []string{"n1", "n2", "n1", "n2", "n1", "n2", "n1", "n2", "n1", "n2", "n1"}
	if len(got) != len(want) {
		t.Fatalf("handled %d events %v, want %d %v", len(got), got, len(want), want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("event %d went to %q, want %q", i, got[i], want[i])
		}
	}
	if res.Time != sum {
		t.Errorf("final time = %d, want sum of delays %d", res.Time, sum)
	}
	if res.Reason != StopQueueEmpty {
		t.Errorf("stop reason = %v, want %v", res.Reason, StopQueueEmpty)
	}
	if res.Steps != len(want) {
		t.Errorf("steps = %d, want %d", res.Steps, len(want))
	}
}

func TestScheduleRefusesThePast(t *testing.T) {
	s := New(1000)
	if err := s.Schedule(NewStart(500, "n1")); err != nil {
		t.Fatal(err)
	}

	var schedErr error
	_, err := s.Run(func(s *Sim, ev Event) error {
		schedErr = s.Schedule(NewStart(400, "n1"))
		return nil
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if !errors.Is(schedErr, ErrPast) {
		t.Errorf("Schedule(400) at time 500: error = %v, want ErrPast", schedErr)
	}
}

func TestScheduleAllowsNow(t *testing.T) {
	s := New(1000)
	if err := s.Schedule(NewStart(0, "n1")); err != nil {
		t.Errorf("Schedule at the current time: error = %v, want nil", err)
	}
}

func TestScheduleRefusesMissingKind(t *testing.T) {
	s := New(1000)
	if err := s.Schedule(Event{Time: 10, Node: "n1"}); !errors.Is(err, ErrNoKind) {
		t.Errorf("Schedule without a kind: error = %v, want ErrNoKind", err)
	}
}

// TestLoopStopsAtTimeLimit ticks every 100 forever. The tick at exactly the
// limit still runs; the one after it does not.
func TestLoopStopsAtTimeLimit(t *testing.T) {
	s := New(1000)
	if err := s.Schedule(NewTimer(0, "n1", "tick", 1)); err != nil {
		t.Fatal(err)
	}

	var last Time
	res, err := s.Run(func(s *Sim, ev Event) error {
		last = ev.Time
		return s.Schedule(NewTimer(s.Now()+100, "n1", "tick", 1))
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if res.Reason != StopTimeLimit {
		t.Errorf("stop reason = %v, want %v", res.Reason, StopTimeLimit)
	}
	if last != 1000 || res.Time != 1000 {
		t.Errorf("last handled = %d, final time = %d; want both 1000", last, res.Time)
	}
	if res.Steps != 11 {
		t.Errorf("steps = %d, want 11 (times 0 to 1000)", res.Steps)
	}
}

func TestLoopStopsOnHandlerError(t *testing.T) {
	boom := errors.New("floret n1: invalid reply")
	s := New(1000)
	for _, at := range []Time{10, 20, 30} {
		if err := s.Schedule(NewStart(at, "n1")); err != nil {
			t.Fatal(err)
		}
	}

	res, err := s.Run(func(s *Sim, ev Event) error {
		if ev.Time == 20 {
			return boom
		}
		return nil
	})
	if !errors.Is(err, boom) {
		t.Fatalf("Run() error = %v, want %v", err, boom)
	}
	if res.Reason != StopError {
		t.Errorf("stop reason = %v, want %v", res.Reason, StopError)
	}
	if res.Time != 20 || res.Steps != 2 {
		t.Errorf("stopped at time %d after %d steps; want time 20 after 2", res.Time, res.Steps)
	}
}

func TestLoopEmptyQueue(t *testing.T) {
	s := New(1000)
	called := false
	res, err := s.Run(func(s *Sim, ev Event) error {
		called = true
		return nil
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if called {
		t.Error("handler called on an empty queue")
	}
	if res != (Result{Reason: StopQueueEmpty}) {
		t.Errorf("Run() = %+v, want an empty run", res)
	}
}

func TestStopReasonString(t *testing.T) {
	cases := map[StopReason]string{
		StopQueueEmpty: "queue empty",
		StopTimeLimit:  "time limit",
		StopError:      "error",
		0:              "StopReason(0)",
	}
	for r, want := range cases {
		if got := r.String(); got != want {
			t.Errorf("StopReason(%d).String() = %q, want %q", int(r), got, want)
		}
	}
}
