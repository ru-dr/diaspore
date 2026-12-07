// echo is a tiny raw test floret with no SDK: it answers init with its protocol version and every other event with an empty done.
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"os"
)

func main() {
	// -protocol sets the version echo claims; 0 leaves the field out.
	version := flag.Int("protocol", 1, "protocol version to reply with; 0 omits the field")
	flag.Parse()

	in := bufio.NewScanner(os.Stdin)
	out := bufio.NewWriter(os.Stdout)
	for in.Scan() {
		var ev struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal(in.Bytes(), &ev); err != nil {
			fmt.Fprintln(os.Stderr, "echo: bad event:", err)
			os.Exit(1)
		}
		switch ev.Type {
		case "init":
			if *version == 0 {
				out.WriteString(`{"type":"done"}` + "\n")
			} else {
				fmt.Fprintf(out, `{"type":"done","protocol":%d}`+"\n", *version)
			}
		case "message", "timer":
			out.WriteString(`{"type":"done"}` + "\n")
		default:
			// PROTOCOL.md rule 9: unknown event type means stderr and a nonzero exit.
			fmt.Fprintln(os.Stderr, "echo: unknown event type", ev.Type)
			os.Exit(2)
		}
		// Rule 1: flush after every reply.
		out.Flush()
	}
}
