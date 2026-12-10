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
// bars take the seed gradient and the text only gets bold and dim, never the gradient (brand-guide.md, Terminal).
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
	field := func(label, value string) string {
		return style("2", fmt.Sprintf("%-9s", label)) + value
	}
	rev, dirty := buildRevision()
	commit := "unknown"
	if rev != "" {
		commit = rev
		if dirty {
			commit += style("2", " (modified)")
		}
	}
	text := []string{
		style("1", "Diaspore"),
		style("2", "Seeds for failures."),
		"",
		"Deterministic simulation and failure",
		"search for distributed systems.",
		style("2", strings.Repeat("─", 36)),
		field("version", version),
		field("commit", commit),
		field("protocol", fmt.Sprintf("v%d", protocol.Version)),
		field("go", goVersion()+" "+runtime.GOOS+"/"+runtime.GOARCH),
		field("source", "github.com/ru-dr/diaspore"),
	}
	// Center the text on the seed's head and stalk, rows 0 to 18, above the base.
	first := (19-len(text))/2 + 1

	var b strings.Builder
	b.WriteString("\n")
	for i, r := range rows {
		b.WriteString("  ")
		if color {
			b.WriteString(colorize(r, gradientAt(stops, pos[i])))
		} else {
			b.WriteString(r)
		}
		if j := i - first; j >= 0 && j < len(text) && text[j] != "" {
			b.WriteString(strings.Repeat(" ", width-utf8.RuneCountInString(r)+5))
			b.WriteString(text[j])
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
