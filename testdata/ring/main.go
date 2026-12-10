// ring is a raw test floret: the nodes pass a hop counter around a ring until it reaches -hops.
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"sort"
)

func main() {
	// -hops is how many hops the message makes before it stops.
	maxHops := flag.Int("hops", 9, "number of hops before the message stops")
	flag.Parse()

	var self, next string
	in := bufio.NewScanner(os.Stdin)
	out := bufio.NewWriter(os.Stdout)
	for in.Scan() {
		var ev struct {
			Type  string          `json:"type"`
			Node  string          `json:"node"`
			Peers []string        `json:"peers"`
			Body  json.RawMessage `json:"body"`
			ID    string          `json:"id"`
		}
		if err := json.Unmarshal(in.Bytes(), &ev); err != nil {
			fmt.Fprintln(os.Stderr, "ring: bad event:", err)
			os.Exit(1)
		}
		switch ev.Type {
		case "init":
			// The ring is every node in sorted order; each node sends to the one after it.
			self = ev.Node
			all := append(append([]string{}, ev.Peers...), self)
			sort.Strings(all)
			for i, n := range all {
				if n == self {
					next = all[(i+1)%len(all)]
				}
			}
			if self == all[0] {
				// The first node starts the ring with a timer, so the start is part of the run.
				out.WriteString(`{"type":"done","protocol":1,"set_timers":[{"id":"start","after":1}]}` + "\n")
			} else {
				out.WriteString(`{"type":"done","protocol":1}` + "\n")
			}
		case "timer":
			fmt.Fprintf(out, `{"type":"done","send":[{"to":%q,"body":{"hop":1}}]}`+"\n", next)
		case "message":
			var body struct {
				Hop int `json:"hop"`
			}
			json.Unmarshal(ev.Body, &body)
			if body.Hop < *maxHops {
				fmt.Fprintf(out, `{"type":"done","send":[{"to":%q,"body":{"hop":%d}}],"log":["hop=%d"]}`+"\n", next, body.Hop+1, body.Hop)
			} else {
				fmt.Fprintf(out, `{"type":"done","log":["hop=%d"]}`+"\n", body.Hop)
			}
		default:
			fmt.Fprintln(os.Stderr, "ring: unknown event type", ev.Type)
			os.Exit(2)
		}
		out.Flush()
	}
}
