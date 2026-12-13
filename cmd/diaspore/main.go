// Command diaspore runs deterministic simulations of florets (design.md section 11).
package main

import (
	"fmt"
	"io"
	"os"
	"runtime"
	"runtime/debug"
	"strings"
	"unicode/utf8"

	"github.com/ru-dr/diaspore/internal/protocol"
)

// version is set by GoReleaser with -ldflags "-X main.version=v0.1.0" (ADR 0031). Any other build takes the module
// version Go recorded: v0.1.0 from "go install github.com/ru-dr/diaspore/cmd/diaspore@v0.1.0", or a pseudo-version
// naming the commit from "go build" in a checkout. A .pappus and the coordinator's worker check both carry it.
var version = "dev"

// moduleVersion is the module version Go recorded at build time, or fallback when there is none, such as under go test.
func moduleVersion(fallback string) string {
	info, ok := debug.ReadBuildInfo()
	if !ok || info.Main.Version == "" || info.Main.Version == "(devel)" {
		return fallback
	}
	return info.Main.Version
}

const usage = `usage: diaspore <command> [flags]

commands:
  run                 run one seed of a config and write its trace
  dandelion           sweep many seeds and save a .pappus for each one that fails
  replay              run a .pappus again and check its trace hash
  coordinator         hand out a sweep's seeds to workers on other machines
  worker              join a coordinator's sweep and run its seeds
  check-determinism   run one seed twice and compare the traces
  version             print the version

Run "diaspore <command> -h" for a command's flags.
`

func main() {
	// -X only sets a variable with a constant value, so the go install fallback is applied here, not in its declaration.
	if version == "dev" {
		version = moduleVersion("dev")
	}
	os.Exit(dispatch(os.Args[1:], os.Stdout, os.Stderr))
}

// dispatch runs one command and returns the exit code: 0 for success, 1 for a failed run (for check-determinism,
// traces that differ), 2 for bad usage.
func dispatch(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		// The first-run screen: the seed, then how to use it.
		fmt.Fprint(stdout, banner(useColor())+"\n"+usage)
		return 0
	}
	switch args[0] {
	case "run":
		return runCmd(args[1:], stdout, stderr)
	case "dandelion":
		return dandelionCmd(args[1:], stdout, stderr)
	case "replay":
		return replayCmd(args[1:], stdout, stderr)
	case "coordinator":
		return coordinatorCmd(args[1:], stdout, stderr)
	case "worker":
		return workerCmd(args[1:], stdout, stderr)
	case "check-determinism":
		return checkDeterminism(args[1:], stdout, stderr)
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

// banner sets the name, tagline, and build facts beside the seed, drawn from the real mark. With color the
// bars take the seed gradient by row, and only the words that matter get one solid seed color each:
// the name and "Seeds" green, "failures" and "(modified)" coral, the version amber (brand-guide.md, Terminal).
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
	style := func(code, text string) string {
		if !color {
			return text
		}
		return "\x1b[" + code + "m" + text + "\x1b[0m"
	}
	// paint gives one word one solid color from the seed gradient: 0 is the green head, 0.45 amber, 1 the coral base.
	paint := func(text string, t float64, bold bool) string {
		if !color {
			return text
		}
		c := gradientAt(stops, t)
		attr := ""
		if bold {
			attr = "1;"
		}
		return fmt.Sprintf("\x1b[%s38;2;%d;%d;%dm%s\x1b[0m", attr, c[0], c[1], c[2], text)
	}
	rev, dirty := buildRevision()
	commit := "unknown"
	if rev != "" {
		commit = rev
		if dirty {
			commit += " " + paint("(modified)", 1, false)
		}
	}
	type line struct {
		label, value, raw string
	}
	lines := []line{
		{raw: paint("Diaspore", 0, true)},
		{raw: paint("Seeds", 0, false) + " for " + paint("failures", 1, false) + "."},
		{},
		{raw: "Deterministic simulation and failure"},
		{raw: "search for distributed systems."},
		{raw: style("2", strings.Repeat("─", 36))},
		{label: "version", value: paint(version, 0.45, false)},
		{label: "commit", value: commit},
		{label: "protocol", value: fmt.Sprintf("v%d", protocol.Version)},
		{label: "go", value: goVersion() + " " + runtime.GOOS + "/" + runtime.GOARCH},
		{label: "source", value: "github.com/ru-dr/diaspore"},
	}
	// Center the text on the seed's head and stalk, rows 0 to 18, above the base.
	first := (19-len(lines))/2 + 1

	var b strings.Builder
	b.WriteString("\n")
	for i, r := range rows {
		b.WriteString("  ")
		if color {
			b.WriteString(colorize(r, gradientAt(stops, pos[i])))
		} else {
			b.WriteString(r)
		}
		if j := i - first; j >= 0 && j < len(lines) {
			l := lines[j]
			text := l.raw
			if l.label != "" {
				text = style("2", fmt.Sprintf("%-9s", l.label)) + l.value
			}
			if text != "" {
				b.WriteString(strings.Repeat(" ", width-utf8.RuneCountInString(r)+5))
				b.WriteString(text)
			}
		}
		b.WriteString("\n")
	}
	b.WriteString("\n")
	return b.String()
}

// buildRevision returns the short commit a build came from and whether the tree had changes, when Go
// recorded them (go build in a git checkout does; go run does not always).
func buildRevision() (string, bool) {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "", false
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
	if len(rev) > 7 {
		rev = rev[:7]
	}
	return rev, dirty
}

// goVersion drops a toolchain's experiment suffix, such as "-X:nodwarf5" on some Linux distributions.
func goVersion() string {
	v, _, _ := strings.Cut(runtime.Version(), "-X:")
	return v
}
