// clock-reader is a raw test floret that breaks determinism on purpose: it logs the real clock (CP12).
// Its init reply never changes, so the first difference between two runs is its first timer step.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"time"
)

func main() {
	in := bufio.NewScanner(os.Stdin)
	out := bufio.NewWriter(os.Stdout)
	for in.Scan() {
		var ev struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal(in.Bytes(), &ev); err != nil {
			fmt.Fprintln(os.Stderr, "clock-reader: bad event:", err)
			os.Exit(1)
		}
		switch ev.Type {
		case "init":
			out.WriteString(`{"type":"done","protocol":1,"set_timers":[{"id":"tick","after":1000}]}` + "\n")
		case "timer":
			// The bug: the real clock, which is different on every run.
			fmt.Fprintf(out, `{"type":"done","log":["now=%d"],"set_timers":[{"id":"tick","after":1000}]}`+"\n", time.Now().UnixNano())
		default:
			fmt.Fprintln(os.Stderr, "clock-reader: unexpected event type", ev.Type)
			os.Exit(2)
		}
		out.Flush()
	}
}
