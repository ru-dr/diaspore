package capitulum

import (
	"github.com/ru-dr/diaspore/internal/protocol"
	"github.com/ru-dr/diaspore/internal/vtime"
)

// TimerSet asks the loop to fire a node's timer at At. Gen tells a live timer from a cancelled one (CP10).
type TimerSet struct {
	Node string
	ID   string
	At   vtime.Time
	Gen  uint64
}

// cancelTimers forgets each pending id. An id that is not pending is ignored, since it may have just fired.
func (c *Capitulum) cancelTimers(name string, ids []string) {
	for _, id := range ids {
		delete(c.timers[name], id)
	}
}

// setTimers gives each timer a new generation, so any older event for the same id is skipped when it pops.
func (c *Capitulum) setTimers(name string, now vtime.Time, sets []protocol.SetTimer) []TimerSet {
	out := make([]TimerSet, 0, len(sets))
	for _, st := range sets {
		c.nextGen++
		c.timers[name][st.ID] = c.nextGen
		out = append(out, TimerSet{Node: name, ID: st.ID, At: now + st.After, Gen: c.nextGen})
	}
	return out
}

// FireTimer sends a timer event at time now if that timer is still live, and reports whether it fired.
// A timer that was cancelled, replaced, or wiped by a crash is skipped without an error.
func (c *Capitulum) FireTimer(name, id string, gen uint64, now vtime.Time) (Effects, bool, error) {
	if err := c.known(name); err != nil {
		return Effects{}, false, err
	}
	if !c.Up(name) || c.timers[name][id] != gen {
		return Effects{}, false, nil
	}
	delete(c.timers[name], id)
	eff, err := c.Send(name, now, protocol.NewTimer(now, id))
	return eff, true, err
}

// PendingTimers returns how many timers a node has waiting.
func (c *Capitulum) PendingTimers(name string) int {
	return len(c.timers[name])
}
