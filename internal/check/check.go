package check

import (
	"fmt"

	"github.com/ru-dr/diaspore/internal/config"
	"github.com/ru-dr/diaspore/internal/vtime"
	"github.com/ru-dr/diaspore/internal/workload"
)

// Violation is one break of a checker's rule.
type Violation interface {
	String() string // one line naming the requests involved
	At() vtime.Time // the virtual time it shows up, for the .pappus
}

// Result is one checker's verdict on a history.
type Result struct {
	Checker    string      // its name in diaspore.yaml
	Violations []Violation // empty when the history passes
}

func (r Result) Passed() bool { return len(r.Violations) == 0 }

// Run runs the named checkers over a history, in the order given.
func Run(names []string, history []workload.Entry) ([]Result, error) {
	out := make([]Result, 0, len(names))
	for _, name := range names {
		var vs []Violation
		switch name {
		case config.CheckAckedWrites:
			for _, v := range AckedWrites(history) {
				vs = append(vs, v)
			}
		case config.CheckLinearizability:
			for _, v := range Linearizable(history) {
				vs = append(vs, v)
			}
		default:
			return nil, fmt.Errorf("check: no checker named %q", name)
		}
		out = append(out, Result{Checker: name, Violations: vs})
	}
	return out, nil
}
