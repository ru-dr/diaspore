// kv is a raw test floret that answers client put and get requests from its own memory (ADR 0021).
// Each node keeps a separate copy with no replication, so it is only for wiring tests, not for checkers.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
)

func main() {
	data := map[string]string{}
	in := bufio.NewScanner(os.Stdin)
	out := bufio.NewWriter(os.Stdout)
	for in.Scan() {
		var ev struct {
			Type string `json:"type"`
			From string `json:"from"`
			Body struct {
				Op    string  `json:"op"`
				Req   uint64  `json:"req"`
				Key   string  `json:"key"`
				Value *string `json:"value"`
			} `json:"body"`
		}
		if err := json.Unmarshal(in.Bytes(), &ev); err != nil {
			fmt.Fprintln(os.Stderr, "kv: bad event:", err)
			os.Exit(1)
		}
		switch ev.Type {
		case "init":
			out.WriteString(`{"type":"done","protocol":1}` + "\n")
		case "message":
			reply := map[string]any{"req": ev.Body.Req}
			switch ev.Body.Op {
			case "put":
				data[ev.Body.Key] = *ev.Body.Value
				reply["op"] = "put_ok"
			case "get":
				reply["op"] = "get_ok"
				if v, ok := data[ev.Body.Key]; ok {
					reply["value"] = v
				}
			default:
				reply["op"], reply["reason"] = "error", "unknown op"
			}
			line, _ := json.Marshal(map[string]any{"type": "done", "send": []any{map[string]any{"to": ev.From, "body": reply}}})
			out.Write(append(line, '\n'))
		default:
			out.WriteString(`{"type":"done"}` + "\n")
		}
		out.Flush()
	}
}
