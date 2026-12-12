// kv is a small replicated key-value floret that speaks the raw protocol (PROTOCOL.md) with no SDK.
// It imports nothing from Diaspore, so it keeps its own copy of the request and reply shapes in ADR 0021.
//
// Replication (ADR 0023):
//   - The first node name in sorted order is the primary. Other nodes forward client requests to it.
//   - The primary applies a put, sends it to every follower, and answers put_ok once a majority of nodes,
//     counting itself, hold it: one follower out of three.
//   - The primary answers every get from its own copy.
//
// Two planted bugs, picked with -bug (ADR 0023). Only one is ever on:
//   - flush, the default: the primary keeps writes in memory and saves them to store only when its flush
//     timer fires, after it may already have answered put_ok. A primary crash in that window loses an acked write.
//   - stale-reads: followers answer gets from their own copy, which may not have the latest write yet.
//     No write is lost, but a client can read an old value after its put was acked.
//   - none: the primary saves each write before sending it on, and every get goes to the primary.
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
)

// The values -bug accepts.
const (
	bugFlush      = "flush"
	bugStaleReads = "stale-reads"
	bugNone       = "none"
)

// reqPrefix starts the store keys that hold the last put applied for each client, such as _req/c1.
// Client keys must not start with it.
const reqPrefix = "_req/"

// flushAfter is how long the buggy primary keeps a write in memory before saving it, in microseconds.
const flushAfter = 50_000

// event is one line on stdin. Fields that one event type does not use stay empty.
type event struct {
	Type   string            `json:"type"`
	Time   int64             `json:"time"`
	Node   string            `json:"node"`
	Peers  []string          `json:"peers"`
	Stored map[string]string `json:"stored"`
	From   string            `json:"from"`
	Body   json.RawMessage   `json:"body"`
	ID     string            `json:"id"`
}

// request is a client request (ADR 0021), as it arrives from the client or inside a forward.
type request struct {
	Op    string  `json:"op"`
	Req   uint64  `json:"req"`
	Key   string  `json:"key"`
	Value *string `json:"value,omitempty"`
}

// peerMsg is a message between nodes.
type peerMsg struct {
	Op     string   `json:"op"`              // forward, replicate, replicated
	Client string   `json:"client"`          // the client the request came from
	Req    uint64   `json:"req"`             // that client's request id
	Body   *request `json:"body,omitempty"`  // forward: the request as the client sent it
	Key    string   `json:"key,omitempty"`   // replicate
	Value  string   `json:"value,omitempty"` // replicate
}

type send struct {
	To   string `json:"to"`
	Body any    `json:"body"`
}

type timer struct {
	ID    string `json:"id"`
	After int64  `json:"after"`
}

// reply is the done line written for each event.
type reply struct {
	Type      string             `json:"type"`
	Protocol  int                `json:"protocol,omitempty"`
	Send      []send             `json:"send,omitempty"`
	SetTimers []timer            `json:"set_timers,omitempty"`
	Store     map[string]*string `json:"store,omitempty"`
	Log       []string           `json:"log,omitempty"`
}

// waiting is a put the primary has applied but not yet answered.
type waiting struct {
	client string
	req    uint64
}

// node is everything one floret keeps in memory. A crash wipes it, and init rebuilds it from stored.
type node struct {
	bug     string // one of the bug constants
	name    string
	primary string
	peers   map[string]bool
	order   []string // peers in the order init gave them, so sends come out the same every run

	data     map[string]string           // the primary's copy, answered by gets; a follower's copy of what it stored
	dirty    map[string]string           // buggy primary: writes not yet saved
	flushing bool                        // buggy primary: the flush timer is pending
	pending  map[waiting]map[string]bool // primary: puts not yet answered, and the followers that stored each
	lastReq  map[string]uint64           // primary: the req of the last put applied for each client
}

func main() {
	bug := flag.String("bug", bugFlush, "planted bug to turn on: flush, stale-reads, or none")
	flag.Parse()
	if *bug != bugFlush && *bug != bugStaleReads && *bug != bugNone {
		fmt.Fprintf(os.Stderr, "kv: -bug must be flush, stale-reads, or none, not %q\n", *bug)
		os.Exit(2)
	}
	if err := serve(os.Stdin, os.Stdout, *bug); err != nil {
		fmt.Fprintln(os.Stderr, "kv:", err)
		os.Exit(1)
	}
}

// serve answers events from in, one done line each, until in ends.
func serve(in io.Reader, out io.Writer, bug string) error {
	n := &node{bug: bug}
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	w := bufio.NewWriter(out)
	for sc.Scan() {
		var ev event
		if err := json.Unmarshal(sc.Bytes(), &ev); err != nil {
			return fmt.Errorf("bad event: %v", err)
		}
		r, err := n.handle(ev)
		if err != nil {
			return err
		}
		r.Type = "done"
		line, err := json.Marshal(r)
		if err != nil {
			return err
		}
		w.Write(append(line, '\n'))
		if err := w.Flush(); err != nil {
			return err
		}
	}
	return sc.Err()
}

func (n *node) handle(ev event) (*reply, error) {
	r := &reply{}
	switch ev.Type {
	case "init":
		n.init(ev)
		r.Protocol = 1
		if n.isPrimary() {
			r.Log = append(r.Log, fmt.Sprintf("primary, %d keys stored", len(n.data)))
		}
	case "message":
		if n.peers[ev.From] {
			var m peerMsg
			if err := json.Unmarshal(ev.Body, &m); err != nil {
				return nil, fmt.Errorf("bad message from %s: %v", ev.From, err)
			}
			n.fromPeer(r, ev.From, m)
		} else {
			var q request
			if err := json.Unmarshal(ev.Body, &q); err != nil {
				return nil, fmt.Errorf("bad request from %s: %v", ev.From, err)
			}
			n.fromClient(r, ev.From, q)
		}
	case "timer":
		if ev.ID == "flush" {
			n.flush(r)
		}
	default:
		return nil, fmt.Errorf("unknown event type %q", ev.Type)
	}
	return r, nil
}

func (n *node) init(ev event) {
	names := append([]string{ev.Node}, ev.Peers...)
	sort.Strings(names)
	*n = node{
		bug:     n.bug,
		name:    ev.Node,
		primary: names[0],
		peers:   map[string]bool{},
		order:   ev.Peers,
		data:    map[string]string{},
		dirty:   map[string]string{},
		pending: map[waiting]map[string]bool{},
		lastReq: map[string]uint64{},
	}
	for _, p := range ev.Peers {
		n.peers[p] = true
	}
	for k, v := range ev.Stored {
		if client, ok := strings.CutPrefix(k, reqPrefix); ok {
			n.lastReq[client], _ = strconv.ParseUint(v, 10, 64)
		} else {
			n.data[k] = v
		}
	}
}

func (n *node) isPrimary() bool { return n.name == n.primary }

// acksNeeded is how many followers must store a put before the primary answers: with the primary,
// that makes a majority of all nodes.
func (n *node) acksNeeded() int { return (len(n.order) + 1) / 2 }

// fromClient handles a request sent straight to this node.
func (n *node) fromClient(r *reply, client string, q request) {
	if !n.isPrimary() && n.bug == bugStaleReads && q.Op == "get" {
		// The stale-reads bug: a follower answers from its own copy, which may be behind the primary.
		r.Send = append(r.Send, send{To: client, Body: getOK(q.Req, n.data, q.Key)})
		return
	}
	if !n.isPrimary() {
		r.Send = append(r.Send, send{To: n.primary, Body: peerMsg{Op: "forward", Client: client, Req: q.Req, Body: &q}})
		return
	}
	n.serveRequest(r, client, q)
}

// serveRequest is the primary answering a client request, sent to it directly or forwarded.
func (n *node) serveRequest(r *reply, client string, q request) {
	switch q.Op {
	case "get":
		r.Send = append(r.Send, send{To: client, Body: getOK(q.Req, n.data, q.Key)})
	case "put":
		if q.Value == nil {
			r.Send = append(r.Send, send{To: client, Body: errorBody(q.Req, "put without a value")})
			return
		}
		// Clients number their requests upward and send one at a time (ADR 0021, ADR 0022), so a put
		// numbered no higher than the last one applied is a duplicate or a late copy. Applying it again
		// could overwrite a newer write, so it is skipped without an answer.
		if q.Req <= n.lastReq[client] {
			return
		}
		n.lastReq[client] = q.Req
		n.put(r, client, q.Req, q.Key, *q.Value)
	default:
		r.Send = append(r.Send, send{To: client, Body: errorBody(q.Req, "unknown op")})
	}
}

func (n *node) put(r *reply, client string, req uint64, key, value string) {
	n.data[key] = value
	last := strconv.FormatUint(req, 10)
	if n.bug != bugFlush {
		r.Store = map[string]*string{key: &value, reqPrefix + client: &last}
	} else {
		// The flush bug: the write sits in memory until the flush timer fires.
		n.dirty[key] = value
		n.dirty[reqPrefix+client] = last
		if !n.flushing {
			n.flushing = true
			r.SetTimers = append(r.SetTimers, timer{ID: "flush", After: flushAfter})
		}
	}
	if n.acksNeeded() == 0 {
		r.Send = append(r.Send, send{To: client, Body: map[string]any{"op": "put_ok", "req": req}})
		return
	}
	n.pending[waiting{client, req}] = map[string]bool{}
	for _, p := range n.order {
		r.Send = append(r.Send, send{To: p, Body: peerMsg{Op: "replicate", Client: client, Req: req, Key: key, Value: value}})
	}
}

func (n *node) fromPeer(r *reply, from string, m peerMsg) {
	switch m.Op {
	case "forward":
		if n.isPrimary() && m.Body != nil {
			n.serveRequest(r, m.Client, *m.Body)
		}
	case "replicate":
		// Followers save before confirming. Messages can arrive out of order, so a follower's copy
		// may hold an older value; only the stale-reads bug ever reads it.
		v := m.Value
		n.data[m.Key] = v
		r.Store = map[string]*string{m.Key: &v}
		r.Send = append(r.Send, send{To: from, Body: peerMsg{Op: "replicated", Client: m.Client, Req: m.Req}})
	case "replicated":
		// Counted per follower, so a duplicated confirmation counts once. Confirmations after the answer,
		// and ones for puts from before a crash, find nothing waiting and are ignored.
		w := waiting{m.Client, m.Req}
		acked, ok := n.pending[w]
		if !ok {
			return
		}
		acked[from] = true
		if len(acked) >= n.acksNeeded() {
			delete(n.pending, w)
			r.Send = append(r.Send, send{To: m.Client, Body: map[string]any{"op": "put_ok", "req": m.Req}})
		}
	}
}

// flush saves the buffered writes. encoding/json sorts the store keys, so the reply is the same every run.
func (n *node) flush(r *reply) {
	n.flushing = false
	if len(n.dirty) == 0 {
		return
	}
	r.Store = map[string]*string{}
	for k, v := range n.dirty {
		r.Store[k] = &v
	}
	n.dirty = map[string]string{}
}

// getOK answers a get from one copy of the data. A key with no value has no value field (ADR 0021).
func getOK(req uint64, data map[string]string, key string) map[string]any {
	body := map[string]any{"op": "get_ok", "req": req}
	if v, ok := data[key]; ok {
		body["value"] = v
	}
	return body
}

func errorBody(req uint64, reason string) map[string]any {
	return map[string]any{"op": "error", "req": req, "reason": reason}
}
