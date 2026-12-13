package dandelion

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/ru-dr/diaspore/internal/config"
	"github.com/ru-dr/diaspore/internal/pappus"
	"github.com/ru-dr/diaspore/internal/protocol"
)

func testJob(t *testing.T, cfg *config.Config, r Range, lease time.Duration) Job {
	t.Helper()
	progs, err := pappus.Programs(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return Job{Diaspore: "test", Protocol: protocol.Version, Config: cfg, Programs: progs, Seeds: r, Lease: lease}
}

func seedsOf(found []Found) []uint64 {
	var out []uint64
	for _, f := range found {
		out = append(out, f.Seed)
	}
	return out
}

// work runs a worker in the background and returns a channel with its result.
func work(ctx context.Context, url string, cfg *config.Config, name string, n int) <-chan error {
	done := make(chan error, 1)
	go func() {
		done <- Work(ctx, WorkerOptions{URL: url, Config: cfg, Diaspore: "test", Workers: n, Name: name})
	}()
	return done
}

func wait(t *testing.T, c *Coordinator) {
	t.Helper()
	select {
	case <-c.Finished():
	case <-time.After(2 * time.Minute):
		t.Fatalf("the sweep did not finish: %+v", c.Result().Summary)
	}
}

// TestAcrossWorkersMatchesLocal: two machines' worth of workers find the same failing seeds as one machine,
// each seed is reported once, and every trace agrees (CP24).
func TestAcrossWorkersMatchesLocal(t *testing.T) {
	cfg := kvConfig(t)
	r := Range{1, 40}
	local, err := Sweep(context.Background(), cfg, r, Options{Workers: 4})
	if err != nil {
		t.Fatal(err)
	}
	c, err := NewCoordinator(testJob(t, cfg, r, 10*time.Second), 3)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(c.Handler())
	defer srv.Close()
	a := work(context.Background(), srv.URL, kvConfig(t), "host-a", 2)
	b := work(context.Background(), srv.URL, kvConfig(t), "host-b", 2)
	wait(t, c)
	for _, done := range []<-chan error{a, b} {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	res := c.Result()
	if got, want := seedsOf(res.Failed), seedsOf(local.Failed); !reflect.DeepEqual(got, want) {
		t.Fatalf("workers found %v, one machine found %v", got, want)
	}
	s := res.Summary
	if s.Seeds != r.Len() || s.Duplicates != 0 || len(s.HashMismatches) != 0 || s.Reassigned != 0 {
		t.Fatalf("summary %+v: want every seed once, no duplicates, mismatches, or reassignments", s)
	}
	if len(s.LeasesByWorker) != 4 {
		t.Errorf("leases by worker %v: want all four workers to take some", s.LeasesByWorker)
	}
	if got := res.Metrics.Summary().FailedSeeds; !reflect.DeepEqual(got, append([]uint64{}, seedsOf(local.Failed)...)) {
		t.Errorf("merged metrics list failed seeds %v", got)
	}
}

// TestDeadWorkerRangeGoesToAnother: a worker that takes a range and dies, and one stopped in the middle of a
// range, lose their leases, and the live worker runs those seeds. Nothing is skipped.
func TestDeadWorkerRangeGoesToAnother(t *testing.T) {
	cfg := kvConfig(t)
	r := Range{1, 30}
	local, err := Sweep(context.Background(), cfg, r, Options{Workers: 4})
	if err != nil {
		t.Fatal(err)
	}
	c, err := NewCoordinator(testJob(t, cfg, r, 400*time.Millisecond), 5)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(c.Handler())
	defer srv.Close()

	// A worker that takes a range and is never heard from again.
	body, _ := json.Marshal(LeaseRequest{Worker: "ghost/w1"})
	resp, err := http.Post(srv.URL+pathLease, "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	var l LeaseReply
	json.NewDecoder(resp.Body).Decode(&l)
	resp.Body.Close()
	if l.ID == 0 {
		t.Fatalf("the ghost got no lease: %+v", l)
	}

	// A worker stopped in the middle of its first range.
	ctx, stop := context.WithCancel(context.Background())
	dying := work(ctx, srv.URL, kvConfig(t), "dying", 1)
	time.Sleep(20 * time.Millisecond)
	stop()
	if err := <-dying; !errors.Is(err, context.Canceled) {
		t.Fatalf("stopped worker returned %v", err)
	}

	live := work(context.Background(), srv.URL, kvConfig(t), "live", 2)
	wait(t, c)
	if err := <-live; err != nil {
		t.Fatal(err)
	}
	res := c.Result()
	if got, want := seedsOf(res.Failed), seedsOf(local.Failed); !reflect.DeepEqual(got, want) {
		t.Fatalf("found %v, one machine found %v", got, want)
	}
	if res.Summary.Reassigned < 1 || res.Summary.Seeds != r.Len() {
		t.Fatalf("summary %+v: want the ghost's range reassigned and every seed done", res.Summary)
	}
}

// TestLateReport: a worker whose lease expired reports after another worker finished the same range. Its seeds are
// duplicates, counted once, and a different trace hash is recorded as a mismatch.
func TestLateReport(t *testing.T) {
	cfg := kvConfig(t)
	c, err := NewCoordinator(testJob(t, cfg, Range{1, 4}, time.Second), 4)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(0, 0)
	c.now = func() time.Time { return now }

	slow := c.lease("slow")
	now = now.Add(2 * time.Second) // the slow worker's lease expires
	fast := c.lease("fast")
	if fast.Seeds != slow.Seeds || fast.ID == slow.ID {
		t.Fatalf("fast got %+v, want the slow worker's range %+v again", fast, slow.Seeds)
	}
	if again := c.lease("other"); again.Wait == 0 {
		t.Fatalf("with every range out, want a wait, got %+v", again)
	}
	seeds := func(hash string) []SeedReport {
		var out []SeedReport
		for s := uint64(1); s <= 4; s++ {
			out = append(out, SeedReport{Seed: s, TraceHash: hash})
		}
		return out
	}
	if rr, _ := c.report(Report{ID: fast.ID, Worker: "fast", Seeds: seeds("h")}); rr.Accepted != 4 {
		t.Fatalf("fast report: %+v", rr)
	}
	late := seeds("h")
	late[2].TraceHash = "different"
	if rr, _ := c.report(Report{ID: slow.ID, Worker: "slow", Seeds: late}); rr.Accepted != 0 || rr.Duplicates != 4 {
		t.Fatalf("late report: %+v, want 4 duplicates", rr)
	}
	s := c.Result().Summary
	if s.Duplicates != 4 || !reflect.DeepEqual(s.HashMismatches, []uint64{3}) || s.Reassigned != 1 {
		t.Fatalf("summary %+v", s)
	}
	if l := c.lease("anyone"); !l.Done {
		t.Fatalf("after every seed, want done, got %+v", l)
	}
	if _, err := c.report(Report{Seeds: []SeedReport{{Seed: 99}}}); err == nil {
		t.Fatal("a seed outside the job was accepted")
	}
}

// TestPartialRangeComesBackSmaller: when a lease expires after some of its seeds were reported by someone else,
// only the missing seeds go out again.
func TestPartialRangeComesBackSmaller(t *testing.T) {
	c, err := NewCoordinator(testJob(t, kvConfig(t), Range{1, 6}, time.Second), 6)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(0, 0)
	c.now = func() time.Time { return now }
	l := c.lease("a")
	c.report(Report{ID: 999, Worker: "b", Seeds: []SeedReport{{Seed: 2}, {Seed: 3}, {Seed: 5}}})
	now = now.Add(2 * time.Second)
	var got []Range
	for _, w := range []string{"c", "d", "e"} {
		got = append(got, c.lease(w).Seeds)
	}
	if want := []Range{{1, 1}, {4, 4}, {6, 6}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("after lease %d expired, handed out %v, want %v", l.ID, got, want)
	}
}

func TestMatchRefuses(t *testing.T) {
	cfg := kvConfig(t)
	job := testJob(t, cfg, Range{1, 2}, time.Second)
	if err := Match(job, cfg, "test"); err != nil {
		t.Fatalf("an identical machine was refused: %v", err)
	}
	other := *cfg
	other.Run.Duration = 5
	bad := job
	bad.Programs = []pappus.Program{{Path: job.Programs[0].Path, SHA256: "00"}}
	for name, c := range map[string]struct {
		job      Job
		cfg      *config.Config
		diaspore string
	}{
		"version":  {job, cfg, "other"},
		"config":   {job, &other, "test"},
		"programs": {bad, cfg, "test"},
	} {
		if err := Match(c.job, c.cfg, c.diaspore); !errors.Is(err, ErrMismatch) {
			t.Errorf("%s: got %v, want ErrMismatch", name, err)
		}
	}
}
