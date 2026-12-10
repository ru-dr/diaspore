// Command diaspore runs deterministic simulations of florets (design.md section 11).
package main

import (
	"fmt"
	"io"
	"os"
)

const usage = `usage: diaspore <command> [flags]

commands:
  run    run one seed of a config and write its trace

Run "diaspore <command> -h" for a command's flags.
`

func main() {
	os.Exit(dispatch(os.Args[1:], os.Stdout, os.Stderr))
}

// dispatch runs one command and returns the exit code: 0 for success, 1 for a failed run, 2 for bad usage.
func dispatch(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	switch args[0] {
	case "run":
		return runCmd(args[1:], stdout, stderr)
	case "-h", "-help", "--help", "help":
		fmt.Fprint(stdout, usage)
		return 0
	default:
		fmt.Fprintf(stderr, "diaspore: unknown command %q\n\n%s", args[0], usage)
		return 2
	}
}
