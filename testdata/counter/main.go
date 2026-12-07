// counter is a raw test floret that counts messages, saves the count with store, and continues from it after a restart.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
)

func main() {
	count := 0
	in := bufio.NewScanner(os.Stdin)
	out := bufio.NewWriter(os.Stdout)
	for in.Scan() {
		var ev struct {
			Type   string            `json:"type"`
			Stored map[string]string `json:"stored"`
		}
		if err := json.Unmarshal(in.Bytes(), &ev); err != nil {
			fmt.Fprintln(os.Stderr, "counter: bad event:", err)
			os.Exit(1)
		}
		switch ev.Type {
		case "init":
			// Memory is empty after a crash, so the count comes back only from stored.
			count, _ = strconv.Atoi(ev.Stored["count"])
			out.WriteString(`{"type":"done","protocol":1}` + "\n")
		case "message":
			count++
			fmt.Fprintf(out, `{"type":"done","store":{"count":"%d"},"log":["count=%d"]}`+"\n", count, count)
		case "timer":
			out.WriteString(`{"type":"done"}` + "\n")
		default:
			fmt.Fprintln(os.Stderr, "counter: unknown event type", ev.Type)
			os.Exit(2)
		}
		out.Flush()
	}
}
