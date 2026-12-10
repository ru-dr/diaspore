package sim

import (
	"errors"
	"fmt"

	"github.com/ru-dr/diaspore/internal/vtime"
)

// ErrPast means an event was scheduled before the current virtual time.
var ErrPast = errors.New("event is scheduled in the past")

// ErrNoKind means an event was scheduled without a kind.
var ErrNoKind = errors.New("event has no kind")

// Handler does the work for one event. It may read s.Now() and schedule new
// events, but it never reaches another floret directly.
type Handler func(s *Sim, ev Event) error

type StopReason int

// Stop reasons. The zero StopReason is invalid.
const (
	_ StopReason = iota
	StopQueueEmpty
	StopTimeLimit
	StopError
)

func (r StopReason) String() string {
	switch r {
	case StopQueueEmpty:
		return "queue empty"
	case StopTimeLimit:
		return "time limit"
	case StopError:
		return "error"
	default:
		return fmt.Sprintf("StopReason(%d)", int(r))
	}
}

type Result struct {
	Reason StopReason
	Time   vtime.Time // virtual time of the last handled event
	Steps  int        // events handled
}

// Sim runs events in time order, one at a time, with no goroutines.
type Sim struct {
	clock *Clock
	queue *eventQueue
	limit vtime.Time
}

// New returns a Sim that handles events up to and including time limit.
func New(limit vtime.Time) *Sim {
	return &Sim{clock: simClock(), queue: newQueue(), limit: limit}
}

func (s *Sim) Now() vtime.Time {
	return s.clock.Now()
}

// Schedule adds an event to the queue. It refuses events in the past and
// events without a kind.
func (s *Sim) Schedule(ev Event) error {
	if ev.Kind == 0 {
		return fmt.Errorf("schedule at %d for %q: %w", ev.Time, ev.Node, ErrNoKind)
	}
	if ev.Time < s.Now() {
		return fmt.Errorf("schedule %v at %d, now %d: %w", ev.Kind, ev.Time, s.Now(), ErrPast)
	}
	s.queue.push(ev)
	return nil
}

// Run handles events until the queue is empty, the next event is past the
// time limit, or the handler returns an error.
func (s *Sim) Run(h Handler) (Result, error) {
	res := Result{}
	for {
		ev, ok := s.queue.peek()
		if !ok {
			res.Reason = StopQueueEmpty
			return res, nil
		}
		if ev.Time > s.limit {
			res.Reason = StopTimeLimit
			return res, nil
		}
		s.queue.pop()

		if err := s.clock.advanceTo(ev.Time); err != nil {
			res.Reason = StopError
			return res, err
		}
		res.Time = ev.Time
		res.Steps++

		if err := h(s, ev); err != nil {
			res.Reason = StopError
			return res, err
		}
	}
}
