// Command diaspore runs deterministic simulations of florets (design.md section 11).
package main

import (
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"strings"
	"unicode/utf8"
)

// version is set at release with -ldflags "-X main.version=..."; until v0.1.0 it is dev.
var version = "dev"

const usage = `usage: diaspore <command> [flags]

commands:
  run       run one seed of a config and write its trace
  version   print the version

Run "diaspore <command> -h" for a command's flags.
`

func main() {
	os.Exit(dispatch(os.Args[1:], os.Stdout, os.Stderr))
}

// dispatch runs one command and returns the exit code: 0 for success, 1 for a failed run, 2 for bad usage.
func dispatch(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		// The first-run screen: the seed, then how to use it.
		fmt.Fprint(stdout, banner(useColor())+"\n"+usage)
		return 0
	}
	switch args[0] {
	case "run":
		return runCmd(args[1:], stdout, stderr)
	case "version", "-version", "--version":
		fmt.Fprint(stdout, banner(useColor()))
		return 0
	case "-h", "-help", "--help", "help":
		fmt.Fprint(stdout, "Diaspore: seeds for failures.\n\n"+usage)
		return 0
	default:
		fmt.Fprintf(stderr, "diaspore: unknown command %q\n\n%s", args[0], usage)
		return 2
	}
}

// banner sets the name, tagline, and version beside the seed, drawn from the real mark. With color it uses
// the seed gradient on the bars only; the text stays in the terminal's own color (brand-guide.md, Terminal).
func banner(color bool) string {
	rows, pos := markRows()
	width := 0
	for _, r := range rows {
		width = max(width, utf8.RuneCountInString(r))
	}
	stops := gradientDark
	if lightBackground() {
		stops = gradientLight
	}
	side := map[int]string{
		9:  "Diaspore",
		10: "Seeds for failures.",
		12: "Deterministic simulation and failure",
		13: "search for distributed systems.",
		15: "version " + fullVersion(),
	}
	var b strings.Builder
	for i, r := range rows {
		if color {
			b.WriteString(colorize(r, gradientAt(stops, pos[i])))
		} else {
			b.WriteString(r)
		}
		if text, ok := side[i]; ok {
			b.WriteString(strings.Repeat(" ", width-utf8.RuneCountInString(r)+4))
			b.WriteString(text)
		}
		b.WriteString("\n")
	}
	return b.String()
}

// fullVersion adds the commit a dev build came from, when Go recorded it.
func fullVersion() string {
	if version != "dev" {
		return version
	}
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return version
	}
	rev, dirty := "", false
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			rev = s.Value
		case "vcs.modified":
			dirty = s.Value == "true"
		}
	}
	if len(rev) < 7 {
		return version
	}
	out := version + " (" + rev[:7]
	if dirty {
		out += ", modified"
	}
	return out + ")"
}
