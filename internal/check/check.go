package check

import (
	"fmt"

	"github.com/ru-dr/diaspore/internal/config"
	"github.com/ru-dr/diaspore/internal/workload"
)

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
		switch name {
		case config.CheckAckedWrites:
			out = append(out, Result{Checker: name, Violations: AckedWrites(history)})
		default:
			return nil, fmt.Errorf("check: no checker named %q", name)
		}
	}
	return out, nil
}
