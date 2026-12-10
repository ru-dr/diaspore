package sim

import (
	"errors"

	"github.com/ru-dr/diaspore/internal/vtime"
)

// ErrBackward is returned when asked to move the clock to an earlier time.
var ErrBackward = errors.New("clock cannot move backward")

// Clock is the simulator's virtual clock. It only moves when the loop moves it.
type Clock struct {
	currTime vtime.Time
}

func simClock() *Clock {
	return &Clock{}
}

func (c *Clock) Now() vtime.Time {
	return c.currTime
}

// advanceTo moves the clock forward to t. Moving to the same time is allowed.
func (c *Clock) advanceTo(t vtime.Time) error {
	if t < c.currTime {
		return ErrBackward
	}
	c.currTime = t
	return nil
}
