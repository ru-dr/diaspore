package sim

import (
	"fmt"

	"github.com/ru-dr/diaspore/internal/vtime"
)

// EventKind says what Diaspore must do when an event is popped.
type EventKind int

// Event kinds. The zero EventKind is invalid, so a forgotten kind is easy to spot.
const (
	_ EventKind = iota
	// EventMessage gives a message to a node, or to a client if Node names one.
	EventMessage
	// EventTimer fires a node's timer.
	EventTimer
	// EventCrash kills a node. Nothing is sent to it.
	EventCrash
	// EventStart starts a node, first time or after a crash, and sends it init.
	EventStart
	// EventClientTimeout tells a client to give up on a request still waiting for a reply (CP16).
	EventClientTimeout
)

func (k EventKind) String() string {
	switch k {
	case EventMessage:
		return "message"
	case EventTimer:
		return "timer"
	case EventCrash:
		return "crash"
	case EventStart:
		return "start"
	case EventClientTimeout:
		return "client-timeout"
	default:
		return fmt.Sprintf("EventKind(%d)", int(k))
	}
}

// Event is one action Diaspore must do at a virtual time. See ADR 0005.
// Build it with a New function, so each kind gets the right fields.
type Event struct {
	Time vtime.Time // when it happens; the queue orders by this
	Kind EventKind
	Node string // who it is for: a node, or a client for EventMessage and EventClientTimeout

	Message       MessageData       // EventMessage only
	Timer         TimerData         // EventTimer only
	ClientTimeout ClientTimeoutData // EventClientTimeout only

	// TODO(CP15): partitions may add kinds and a data struct.
}

// MessageData is the part of an event only EventMessage uses.
type MessageData struct {
	From string // the sender, a node or a client
	Body string // the message body as JSON, never changed
}

// TimerData is the part of an event only EventTimer uses.
type TimerData struct {
	ID  string // the id the node chose
	Gen uint64 // skipped when popped if the timer was replaced, cancelled, or wiped by a crash
}

// ClientTimeoutData is the part of an event only EventClientTimeout uses.
type ClientTimeoutData struct {
	Req uint64 // the request to give up on; ignored if it already finished
}

// NewMessage builds a message event for to, sent by from.
func NewMessage(t vtime.Time, to, from, body string) Event {
	return Event{Time: t, Kind: EventMessage, Node: to, Message: MessageData{From: from, Body: body}}
}

func NewTimer(t vtime.Time, node, id string, gen uint64) Event {
	return Event{Time: t, Kind: EventTimer, Node: node, Timer: TimerData{ID: id, Gen: gen}}
}

func NewCrash(t vtime.Time, node string) Event {
	return Event{Time: t, Kind: EventCrash, Node: node}
}

func NewStart(t vtime.Time, node string) Event {
	return Event{Time: t, Kind: EventStart, Node: node}
}

func NewClientTimeout(t vtime.Time, client string, req uint64) Event {
	return Event{Time: t, Kind: EventClientTimeout, Node: client, ClientTimeout: ClientTimeoutData{Req: req}}
}
