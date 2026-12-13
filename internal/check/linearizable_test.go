package check

import (
	"strings"
	"testing"

	"github.com/ru-dr/diaspore/internal/workload"
)

func TestLinearizable(t *testing.T) {
	cases := []struct {
		name    string
		history []workload.Entry
		want    int  // violations
		acked   bool // whether acked-writes also fails it
	}{
		// The build guide's two checks.
		{"valid history passes", []workload.Entry{
			put("c1", 1, "x", "c1-1", 0, 3000, ok),
			get("c2", 1, "x", "c1-1", 4000, 5000, ok),
			put("c1", 2, "x", "c1-2", 6000, 9000, ok),
			get("c2", 2, "x", "c1-2", 10000, 11000, ok),
		}, 0, false},
		{"stale read fails", []workload.Entry{
			put("c1", 1, "x", "c1-1", 0, 3000, ok),
			put("c1", 2, "x", "c1-2", 4000, 6000, ok),
			get("c2", 1, "x", "c1-1", 7000, 8000, ok),
		}, 1, true},

		// Overlap and unknown outcomes.
		{"a get overlapping a put may read either value", []workload.Entry{
			put("c1", 1, "x", "c1-1", 0, 1000, ok),
			put("c1", 2, "x", "c1-2", 2000, 9000, ok),
			get("c2", 1, "x", "c1-1", 3000, 4000, ok),
			get("c3", 1, "x", "c1-2", 3000, 4000, ok),
		}, 0, false},
		{"requests at the same virtual time overlap", []workload.Entry{
			put("c1", 1, "x", "c1-1", 0, 5000, ok),
			get("c2", 1, "x", "", 5000, 6000, ok),
		}, 0, false},
		{"an unknown put may have happened", []workload.Entry{
			put("c1", 1, "x", "c1-1", 0, 1000, unknown),
			get("c2", 1, "x", "c1-1", 90000, 91000, ok),
		}, 0, false},
		{"an unknown put may not have happened", []workload.Entry{
			put("c1", 1, "x", "c1-1", 0, 1000, unknown),
			get("c2", 1, "x", "", 90000, 91000, ok),
		}, 0, false},
		{"gets that did not end ok are left out", []workload.Entry{
			put("c1", 1, "x", "c1-1", 0, 1000, ok),
			get("c2", 1, "x", "", 2000, 3000, fail),
			get("c3", 1, "x", "", 2000, 3000, unknown),
		}, 0, false},
		{"keys are checked apart", []workload.Entry{
			put("c1", 1, "x", "c1-1", 0, 1000, ok),
			put("c1", 2, "y", "c1-2", 2000, 3000, ok),
			get("c2", 1, "x", "c1-1", 4000, 5000, ok),
			get("c2", 2, "y", "c1-2", 6000, 7000, ok),
		}, 0, false},

		// What acked-writes misses (ADR 0024, ADR 0032).
		{"reads go backwards while a put is in flight", []workload.Entry{
			put("c1", 1, "x", "c1-1", 0, 1000, ok),
			put("c1", 2, "x", "c1-2", 2000, 50000, unknown),
			get("c2", 1, "x", "c1-2", 3000, 4000, ok),
			get("c3", 1, "x", "c1-1", 5000, 6000, ok),
		}, 1, false},
		{"reading a failed put's value fails", []workload.Entry{
			put("c1", 1, "x", "c1-1", 0, 1000, fail),
			get("c2", 1, "x", "c1-1", 2000, 3000, ok),
		}, 1, false},
		{"a client's next request at the same time comes after its last one", []workload.Entry{
			put("c3", 22, "x", "c3-22", 1000, 2000, ok),
			put("c3", 23, "x", "c3-23", 2000, 3000, ok),
			get("c3", 24, "x", "c3-22", 4000, 5000, ok),
		}, 1, true},
		{"with another client's event at that time, the tie stays an overlap", []workload.Entry{
			put("c3", 22, "x", "c3-22", 1000, 2000, ok),
			put("c3", 23, "x", "c3-23", 2000, 3000, ok),
			get("c1", 1, "x", "c3-23", 1500, 2000, ok),
			get("c2", 1, "x", "c3-22", 2500, 2600, ok),
		}, 0, false},
		{"reading a value before it was written fails", []workload.Entry{
			get("c2", 1, "x", "c1-1", 0, 1000, ok),
			put("c1", 1, "x", "c1-1", 2000, 3000, ok),
		}, 1, false},
	}
	for _, c := range cases {
		got := Linearizable(c.history)
		if len(got) != c.want {
			t.Errorf("%s: %d violations, want %d: %v", c.name, len(got), c.want, got)
		}
		if acked := len(AckedWrites(c.history)) > 0; acked != c.acked {
			t.Errorf("%s: acked-writes failed=%v, want %v", c.name, acked, c.acked)
		}
	}
}

func TestLinearViolationNamesKeyAndRequest(t *testing.T) {
	h := []workload.Entry{
		put("c1", 1, "k3", "c1-1", 0, 3000, ok),
		put("c1", 2, "k3", "c1-2", 4000, 6000, ok),
		get("c2", 7, "k3", "c1-1", 7000, 8000, ok),
	}
	vs := Linearizable(h)
	if len(vs) != 1 {
		t.Fatalf("got %v", vs)
	}
	s := vs[0].String()
	for _, want := range []string{`key "k3"`, "3 requests", `get by c2 (req 7) at 7000-8000, which returned "c1-1"`} {
		if !strings.Contains(s, want) {
			t.Errorf("%q is missing %q", s, want)
		}
	}
	if vs[0].At() != 8000 {
		t.Errorf("At %d, want 8000, the end of the stale get", vs[0].At())
	}
	// The same history always gives the same report, since it goes into a .pappus.
	for range 20 {
		if again := Linearizable(h)[0].String(); again != s {
			t.Fatalf("report changed between checks:\n%s\n%s", s, again)
		}
	}
}

func TestRunByName(t *testing.T) {
	h := []workload.Entry{
		put("c1", 1, "x", "c1-1", 0, 1000, fail),
		get("c2", 1, "x", "c1-1", 2000, 3000, ok),
	}
	res, err := Run([]string{"acked-writes", "linearizability"}, h)
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 2 || !res[0].Passed() || res[1].Passed() || res[1].Checker != "linearizability" {
		t.Fatalf("got %+v; want acked-writes to pass and linearizability to fail", res)
	}
}
