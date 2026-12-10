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

// version is set at release with -ldflags "-X main.version=v0.1.0"; until then it is dev.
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

// banner sets the name, tagline, and build facts beside the seed, drawn from the real mark. With color the
// bars take the seed gradient by row, the name and rule sweep the gradient left to right, the tagline is
// amber, and each label takes the color of the seed row beside it (brand-guide.md, Terminal).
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
	// sweep colors text one rune at a time along the whole gradient, left to right.
	sweep := func(text, attr string) string {
		if !color {
			return text
		}
		runes := []rune(text)
		var sb strings.Builder
		for i, r := range runes {
			t := 0.0
			if len(runes) > 1 {
				t = float64(i) / float64(len(runes)-1)
			}
			c := gradientAt(stops, t)
			fmt.Fprintf(&sb, "\x1b[%s38;2;%d;%d;%dm%c", attr, c[0], c[1], c[2], r)
		}
		return sb.String() + "\x1b[0m"
	}
	tint := func(text string, t float64) string {
		if !color {
			return text
		}
		return colorize(text, gradientAt(stops, t))
	}
	rev, dirty := buildRevision()
	commit := "unknown"
	if rev != "" {
		commit = rev
		if dirty {
			commit += style("2", " (modified)")
		}
	}
	type line struct {
		label, value, raw string
	}
	lines := []line{
		{raw: sweep("Diaspore", "1;")},
		{raw: tint("Seeds for failures.", 0.45)},
		{},
		{raw: "Deterministic simulation and failure"},
		{raw: "search for distributed systems."},
		{raw: sweep(strings.Repeat("─", 36), "")},
		{label: "version", value: version},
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
		b.WriteString(tint(r, pos[i]))
		if j := i - first; j >= 0 && j < len(lines) {
			l := lines[j]
			text := l.raw
			if l.label != "" {
				// A label takes the gradient color of the seed row beside it, so the block reads with the mark.
				text = tint(fmt.Sprintf("%-9s", l.label), pos[i]) + l.value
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
