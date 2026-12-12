package sim

import "testing"

// TestQueueKeepsEveryField pushes one event of each kind and checks that
// each comes back exactly as pushed, in time order.
func TestQueueKeepsEveryField(t *testing.T) {
	want := []Event{
		NewStart(0, "n1"),
		NewMessage(1000, "n1", "c1", `{"op":"put","key":"x","value":5}`),
		NewMessage(3000, "c1", "n1", `{"op":"put_ok","key":"x"}`),
		NewTimer(301000, "n1", "retry-7", 1),
		NewCrash(400000, "n2"),
		NewStart(1900000, "n2"),
	}

	q := newQueue()
	for i := len(want) - 1; i >= 0; i-- {
		q.push(want[i])
	}
	for i, w := range want {
		got, ok := q.pop()
		if !ok || got != w {
			t.Errorf("pop %d = %+v, %v; want %+v", i, got, ok, w)
		}
	}
}

// TestConstructorsSetOnlyTheirFields checks each New function sets its kind
// and leaves the other kind's data empty.
func TestConstructorsSetOnlyTheirFields(t *testing.T) {
	cases := []struct {
		got  Event
		want Event
	}{
		{NewMessage(10, "n2", "n1", `{}`),
			Event{Time: 10, Kind: EventMessage, Node: "n2", Message: MessageData{From: "n1", Body: `{}`}}},
		{NewTimer(20, "n1", "election", 3),
			Event{Time: 20, Kind: EventTimer, Node: "n1", Timer: TimerData{ID: "election", Gen: 3}}},
		{NewCrash(30, "n2"), Event{Time: 30, Kind: EventCrash, Node: "n2"}},
		{NewStart(40, "n2"), Event{Time: 40, Kind: EventStart, Node: "n2"}},
		{NewClientTimeout(50, "c1", 7),
			Event{Time: 50, Kind: EventClientTimeout, Node: "c1", ClientTimeout: ClientTimeoutData{Req: 7}}},
	}
	p := NewPartition(50, 2, [][]string{{"n1"}, {"n2"}})
	if p.Kind != EventPartition || p.Time != 50 || p.Node != "" || p.Partition.Rule != 2 || len(p.Partition.Groups) != 2 {
		t.Errorf("NewPartition = %+v", p)
	}
	if h := NewHeal(60, 2, nil); h.Kind != EventHeal || h.Partition.Rule != 2 {
		t.Errorf("NewHeal = %+v", h)
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("got %+v, want %+v", c.got, c.want)
		}
	}
}

func TestEventKindString(t *testing.T) {
	cases := map[EventKind]string{
		EventMessage:       "message",
		EventTimer:         "timer",
		EventCrash:         "crash",
		EventStart:         "start",
		EventClientTimeout: "client-timeout",
		EventPartition:     "partition",
		EventHeal:          "heal",
		0:                  "EventKind(0)",
		99:                 "EventKind(99)",
	}
	for k, want := range cases {
		if got := k.String(); got != want {
			t.Errorf("EventKind(%d).String() = %q, want %q", int(k), got, want)
		}
	}
}
