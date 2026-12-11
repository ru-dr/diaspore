// Package workload holds the virtual clients and the history they record (CP16).
// The request, reply, and history shapes are fixed by ADR 0021.
package workload

import "github.com/ru-dr/diaspore/internal/vtime"

type Op string

const (
	OpPut Op = "put"
	OpGet Op = "get"
)

// Reply ops a floret sends back to a client.
const (
	ReplyPutOK = "put_ok"
	ReplyGetOK = "get_ok"
	ReplyError = "error"
)

type Outcome string

// Unknown means the client timed out, so the operation may or may not have happened.
const (
	OK      Outcome = "ok"
	Fail    Outcome = "fail"
	Unknown Outcome = "unknown"
)

// Request is the body of a message from a client to a floret.
type Request struct {
	Op    Op      `json:"op"`
	Req   uint64  `json:"req"`
	Key   string  `json:"key"`
	Value *string `json:"value,omitempty"` // set for put only
}

// Reply is the body of a message from a floret to a client.
type Reply struct {
	Op     string  `json:"op"`
	Req    uint64  `json:"req"`
	Value  *string `json:"value,omitempty"`  // get_ok only; missing means the key has no value
	Reason string  `json:"reason,omitempty"` // error only
}

// Entry is one line of history.jsonl: one request and how it ended.
type Entry struct {
	Client  string     `json:"client"`
	Node    string     `json:"node"`
	Req     uint64     `json:"req"`
	Op      Op         `json:"op"`
	Key     string     `json:"key"`
	Value   *string    `json:"value"` // value written by a put, or read by an ok get; null otherwise
	Start   vtime.Time `json:"start"`
	End     vtime.Time `json:"end"`
	Outcome Outcome    `json:"outcome"`
}
