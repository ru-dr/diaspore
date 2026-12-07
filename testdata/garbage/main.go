// garbage is a misbehaving test floret: -mode picks how it breaks the protocol.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"strings"
)

func main() {
	// junk: reply with text that is not JSON. exit: quit before replying. long: reply with a line over 1 MiB. silent: never reply.
	mode := flag.String("mode", "junk", "junk, exit, long, or silent")
	flag.Parse()

	in := bufio.NewScanner(os.Stdin)
	out := bufio.NewWriter(os.Stdout)
	for in.Scan() {
		switch *mode {
		case "junk":
			out.WriteString("hello, this is not json\n")
		case "exit":
			fmt.Fprintln(os.Stderr, "garbage: giving up before replying")
			os.Exit(3)
		case "long":
			out.WriteString(`{"type":"done","log":["` + strings.Repeat("x", 1<<20+100) + `"]}` + "\n")
		case "silent":
			// Read the event and never answer, so the watchdog has to step in.
			continue
		default:
			fmt.Fprintln(os.Stderr, "garbage: unknown mode", *mode)
			os.Exit(1)
		}
		out.Flush()
	}
}
