package check

import (
	"strings"
	"testing"

	"github.com/ru-dr/diaspore/internal/vtime"
	"github.com/ru-dr/diaspore/internal/workload"
)

func put(client string, req uint64, key, value string, start, end vtime.Time, out workload.Outcome) workload.Entry {
	return workload.Entry{Client: client, Node: "n1", Req: req, Op: workload.OpPut, Key: key, Value: &value, Start: start, End: end, Outcome: out}
}

// get builds a get entry. An empty value means it read nothing.
func get(client string, req uint64, key, value string, start, end vtime.Time, out workload.Outcome) workload.Entry {
	e := workload.Entry{Client: client, Node: "n2", Req: req, Op: workload.OpGet, Key: key, Start: start, End: end, Outcome: out}
	if value != "" {
		e.Value = &value
	}
	return e
}

const ok, fail, unknown = workload.OK, workload.Fail, workload.Unknown

func TestAckedWrites(t *testing.T) {
	cases := []struct {
		name    string
		history []workload.Entry
		want    int // violations
	}{
		// The build guide's three checks.
		{"clean history passes", []workload.Entry{
			put("c1", 1, "x", "c1-1", 0, 3000, ok),
			get("c2", 1, "x", "c1-1", 4000, 5000, ok),
			put("c1", 2, "x", "c1-2", 6000, 9000, ok),
			get("c2", 2, "x", "c1-2", 10000, 11000, ok),
		}, 0},
		{"lost acked write fails", []workload.Entry{
			put("c1", 1, "x", "c1-1", 0, 3000, ok),
			get("c2", 1, "x", "", 40000, 41000, ok),
		}, 1},
		{"unknown write does not fail by mistake", []workload.Entry{
			put("c1", 1, "x", "c1-1", 0, 3000, ok),
			put("c1", 2, "x", "c1-2", 4000, 1_004_000, unknown), // may or may not have happened
			get("c2", 1, "x", "c1-1", 2_000_000, 2_001_000, ok), // it did not
			get("c2", 2, "x", "c1-2", 2_002_000, 2_003_000, ok), // it did, late
		}, 0},

		// Stale reads.
		{"stale value after a newer ack fails", []workload.Entry{
			put("c1", 1, "x", "c1-1", 0, 3000, ok),
			put("c1", 2, "x", "c1-2", 3000, 6000, ok),
			get("c2", 1, "x", "c1-1", 7000, 7500, ok),
		}, 1},
		{"overlapping puts allow either value", []workload.Entry{
			put("c1", 1, "x", "c1-1", 0, 3000, ok),
			put("c2", 1, "x", "c2-1", 2000, 6000, ok),
			get("c3", 1, "x", "c1-1", 8000, 9000, ok),
			get("c3", 2, "x", "c2-1", 10000, 11000, ok),
		}, 0},
		{"unknown put that started after the ack may overwrite it", []workload.Entry{
			put("c1", 1, "x", "c1-1", 0, 3000, ok),
			put("c2", 1, "x", "c2-1", 5000, 1_005_000, unknown),
			get("c3", 1, "x", "c2-1", 6000, 7000, ok),
		}, 0},
		{"ok put that finished before the ack is older", []workload.Entry{
			put("c2", 1, "x", "c2-1", 0, 1000, ok),
			put("c1", 1, "x", "c1-1", 2000, 3000, ok),
			get("c3", 1, "x", "c2-1", 4000, 5000, ok),
		}, 1},

		// What the get read.
		{"value of a failed put fails", []workload.Entry{
			put("c1", 1, "x", "c1-1", 0, 3000, ok),
			put("c2", 1, "x", "c2-1", 4000, 5000, fail),
			get("c3", 1, "x", "c2-1", 6000, 7000, ok),
		}, 1},
		{"value from a put that started after the get ended fails", []workload.Entry{
			put("c1", 1, "x", "c1-1", 0, 3000, ok),
			get("c3", 1, "x", "c2-1", 4000, 5000, ok),
			put("c2", 1, "x", "c2-1", 6000, 7000, ok),
		}, 1},
		{"nothing acked yet, anything goes", []workload.Entry{
			put("c1", 1, "x", "c1-1", 0, 3000, ok),
			get("c2", 1, "x", "", 1000, 2000, ok),
		}, 0},
		{"other keys do not count", []workload.Entry{
			put("c1", 1, "x", "c1-1", 0, 3000, ok),
			get("c2", 1, "y", "", 4000, 5000, ok),
		}, 0},

		// Edges.
		{"one client's own get right after its ack must see it", []workload.Entry{
			put("c1", 1, "x", "c1-1", 0, 3000, ok),
			get("c1", 2, "x", "", 3000, 4000, ok),
		}, 1},
		{"one client's put after its timeout may still land", []workload.Entry{
			put("c1", 1, "x", "c1-1", 0, 3000, ok),
			put("c1", 2, "x", "c1-2", 3000, 1_003_000, unknown),
			put("c1", 3, "x", "c1-3", 1_003_000, 1_006_000, ok),
			get("c2", 1, "x", "c1-2", 2_000_000, 2_001_000, ok), // the late put 2 overwrote put 3
		}, 0},
		{"another client's get at the ack's own time overlaps", []workload.Entry{
			put("c1", 1, "x", "c1-1", 0, 3000, ok),
			get("c2", 1, "x", "", 3000, 4000, ok),
		}, 0},
		{"gets that did not end ok are skipped", []workload.Entry{
			put("c1", 1, "x", "c1-1", 0, 3000, ok),
			get("c2", 1, "x", "", 4000, 1_004_000, unknown),
			get("c2", 2, "x", "", 1_005_000, 1_006_000, fail),
		}, 0},
		{"failed and unknown puts are never required", []workload.Entry{
			put("c1", 1, "x", "c1-1", 0, 3000, fail),
			put("c1", 2, "x", "c1-2", 4000, 1_004_000, unknown),
			get("c2", 1, "x", "", 2_000_000, 2_001_000, ok),
		}, 0},
		{"every violation is reported", []workload.Entry{
			put("c1", 1, "x", "c1-1", 0, 3000, ok),
			get("c2", 1, "x", "", 4000, 5000, ok),
			get("c2", 2, "x", "", 6000, 7000, ok),
			put("c1", 2, "y", "c1-2", 8000, 9000, ok),
			get("c3", 1, "y", "", 10000, 11000, ok),
		}, 3},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := AckedWrites(tc.history)
			if len(got) != tc.want {
				t.Fatalf("want %d violations, got %d: %v", tc.want, len(got), got)
			}
		})
	}
}

// TestViolationNamesLatestMissedPut checks the report names the newest acked put the get missed, in the
// format the run prints.
func TestViolationNamesLatestMissedPut(t *testing.T) {
	got := AckedWrites([]workload.Entry{
		put("c1", 1, "x", "c1-1", 0, 3000, ok),
		put("c1", 2, "x", "c1-2", 3000, 6000, ok),
		get("c2", 5, "x", "", 7000, 7500, ok),
	})
	want := `get by c2 (req 5) of "x" at 7000 returned nothing, but put "c1-2" by c1 was acked at 6000`
	if len(got) != 1 || got[0].String() != want {
		t.Fatalf("got %v\nwant %s", got, want)
	}
}

// TestFlushBugHistory is the flush bug as TestFlushBug in examples/kv produces it: the put is acked at 3010,
// the primary crashes before its flush and restarts, and the get after the restart reads nothing.
// Crash schedules are CP15, so no real run can produce this history yet.
func TestFlushBugHistory(t *testing.T) {
	got := AckedWrites([]workload.Entry{
		put("c1", 1, "x", "a", 10, 3010, ok),
		get("c1", 2, "x", "", 40_000, 41_010, ok),
	})
	if len(got) != 1 || !strings.Contains(got[0].String(), `put "a" by c1 was acked at 3010`) {
		t.Fatalf("want the lost put reported, got %v", got)
	}
}
