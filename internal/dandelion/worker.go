package dandelion

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/ru-dr/diaspore/internal/config"
	"github.com/ru-dr/diaspore/internal/pappus"
	"github.com/ru-dr/diaspore/internal/protocol"
)

// WorkerOptions say how a machine joins a coordinator's sweep.
type WorkerOptions struct {
	URL      string         // the coordinator, such as http://host-a:7070
	Config   *config.Config // this machine's copy of the config; it must match the job's
	Diaspore string         // this binary's version; it must match the coordinator's
	Workers  int            // seeds to run at once on this machine
	Name     string         // this machine's name in the metrics, such as its host name
	Client   *http.Client   // nil: one with a 30s timeout
}

// ErrMismatch means this machine cannot join the sweep: its Diaspore, protocol, config, or floret programs differ
// from the coordinator's, so its runs would not be the runs the coordinator asked for.
var ErrMismatch = errors.New("does not match the coordinator")

// Work joins the coordinator's sweep and runs ranges on opt.Workers goroutines until every seed is done.
// Cancelling ctx stops the workers where they are, without reporting their unfinished ranges, exactly like a
// machine that dies: the coordinator hands those ranges to someone else once their leases expire.
func Work(ctx context.Context, opt WorkerOptions) error {
	if opt.Workers < 1 {
		return errors.New("dandelion: workers must be at least 1")
	}
	client := opt.Client
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	w := &worker{base: strings.TrimRight(opt.URL, "/"), client: client}
	var job Job
	if err := w.call(ctx, http.MethodGet, pathJob, nil, &job); err != nil {
		return fmt.Errorf("dandelion: asking %s for its job: %w", opt.URL, err)
	}
	if err := Match(job, opt.Config, opt.Diaspore); err != nil {
		return err
	}
	cfg := opt.Config

	var wg sync.WaitGroup
	errs := make([]error, opt.Workers)
	for i := range opt.Workers {
		wg.Add(1)
		go func(i int, name string) {
			defer wg.Done()
			errs[i] = w.loop(ctx, cfg, job, name)
		}(i, fmt.Sprintf("%s/w%d", opt.Name, i+1))
	}
	wg.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return errors.Join(errs...)
}

// Match checks that a machine with config local and Diaspore version diaspore can run job's seeds exactly as the
// coordinator would. The config is compared as the coordinator sent it, so a worker never runs a command it was
// not already set up to run.
func Match(job Job, local *config.Config, diaspore string) error {
	if job.Diaspore != diaspore {
		return fmt.Errorf("dandelion: this Diaspore is %s, the coordinator's is %s: %w", diaspore, job.Diaspore, ErrMismatch)
	}
	if job.Protocol != protocol.Version {
		return fmt.Errorf("dandelion: this Diaspore speaks protocol v%d, the coordinator v%d: %w", protocol.Version, job.Protocol, ErrMismatch)
	}
	want, err := json.Marshal(job.Config)
	if err != nil {
		return err
	}
	got, err := json.Marshal(local)
	if err != nil {
		return err
	}
	if !bytes.Equal(want, got) {
		return fmt.Errorf("dandelion: this machine's config differs from the coordinator's:\n  here:  %s\n  there: %s\n%w", got, want, ErrMismatch)
	}
	progs, err := pappus.Programs(local)
	if err != nil {
		return err
	}
	p := pappus.File{Programs: job.Programs}
	if changed := p.Changed(progs); len(changed) > 0 {
		return fmt.Errorf("dandelion: floret programs differ from the coordinator's: %s: %w", strings.Join(changed, "; "), ErrMismatch)
	}
	return nil
}

type worker struct {
	base   string
	client *http.Client
}

// loop takes ranges until the coordinator says every seed is done.
func (w *worker) loop(ctx context.Context, cfg *config.Config, job Job, name string) error {
	for {
		asked := time.Now()
		var l LeaseReply
		if err := w.call(ctx, http.MethodPost, pathLease, LeaseRequest{Worker: name}, &l); err != nil {
			return err
		}
		rtt := time.Since(asked)
		switch {
		case l.Done:
			return nil
		case l.Wait > 0:
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(l.Wait):
			}
			continue
		}
		seeds, ok := w.run(ctx, cfg, job, name, l)
		if !ok {
			// Stopped or lost the lease: say nothing, and the coordinator gives the range to someone else.
			if ctx.Err() != nil {
				return nil
			}
			continue
		}
		var rr ReportReply
		if err := w.call(ctx, http.MethodPost, pathReport, Report{ID: l.ID, Worker: name, Seeds: seeds, LeaseRTT: rtt}, &rr); err != nil {
			return err
		}
	}
}

// run runs every seed of a lease, renewing the lease as it goes. It reports false when ctx is cancelled or the
// coordinator says the lease has gone to someone else.
func (w *worker) run(ctx context.Context, cfg *config.Config, job Job, name string, l LeaseReply) ([]SeedReport, bool) {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	go func() {
		t := time.NewTicker(job.Lease / 3)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if err := w.call(ctx, http.MethodPost, pathHeartbeat, Heartbeat{ID: l.ID}, nil); errors.Is(err, errGone) {
					stop()
					return
				}
			}
		}
	}()
	var out []SeedReport
	for s := l.Seeds.From; ; s++ {
		if ctx.Err() != nil {
			return nil, false
		}
		o := Seed(cfg, s, name)
		sr := SeedReport{Seed: s, TraceHash: o.TraceHash, Stat: o.Stat}
		if o.Found != nil {
			f := o.Found.Failure
			sr.Failure = &f
		}
		out = append(out, sr)
		if s == l.Seeds.To {
			return out, ctx.Err() == nil
		}
	}
}

var errGone = errors.New("lease gone")

// tries is how many times a call is attempted before the worker gives up on the coordinator.
const tries = 5

// call sends one request, as JSON, and decodes the JSON answer into out. It retries network errors and 5xx
// answers with a growing pause, since a coordinator under load may answer late.
func (w *worker) call(ctx context.Context, method, path string, in, out any) error {
	var body []byte
	if in != nil {
		var err error
		if body, err = json.Marshal(in); err != nil {
			return err
		}
	}
	var last error
	for attempt := range tries {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Duration(attempt) * 200 * time.Millisecond):
			}
		}
		req, err := http.NewRequestWithContext(ctx, method, w.base+path, bytes.NewReader(body))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := w.client.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			last = err
			continue
		}
		data, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		switch {
		case err != nil:
			last = err
			continue
		case resp.StatusCode == http.StatusGone:
			return errGone
		case resp.StatusCode >= 500:
			last = fmt.Errorf("%s %s: %s", method, path, resp.Status)
			continue
		case resp.StatusCode != http.StatusOK:
			return fmt.Errorf("%s %s: %s: %s", method, path, resp.Status, strings.TrimSpace(string(data)))
		}
		if out == nil {
			return nil
		}
		return json.Unmarshal(data, out)
	}
	return last
}
