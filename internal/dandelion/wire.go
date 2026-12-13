package dandelion

import (
	"time"

	"github.com/ru-dr/diaspore/internal/config"
	"github.com/ru-dr/diaspore/internal/metrics"
	"github.com/ru-dr/diaspore/internal/pappus"
)

// The coordinator and its workers speak JSON over HTTP (CP24, ADR 0030). Every message is one of these.
const (
	pathJob       = "/v1/job"
	pathLease     = "/v1/lease"
	pathHeartbeat = "/v1/heartbeat"
	pathReport    = "/v1/report"
)

// Job is what a worker must match before it takes any seeds: the same Diaspore, protocol, config, and floret programs.
type Job struct {
	Diaspore string           `json:"diaspore"`
	Protocol int              `json:"protocol"`
	Config   *config.Config   `json:"config"`
	Programs []pappus.Program `json:"programs"`
	Seeds    Range            `json:"seeds"`
	Lease    time.Duration    `json:"lease"` // a lease not renewed within this long goes to another worker
}

// LeaseRequest asks for the next range of seeds.
type LeaseRequest struct {
	Worker string `json:"worker"` // such as "host-b/w2"
}

// LeaseReply is a range to run, or Done when every seed is finished, or Wait when every range is out on a lease
// that may still expire.
type LeaseReply struct {
	ID    uint64        `json:"id,omitempty"`
	Seeds Range         `json:"seeds,omitempty"`
	Done  bool          `json:"done,omitempty"`
	Wait  time.Duration `json:"wait,omitempty"`
}

// Heartbeat renews a lease. The coordinator answers 410 Gone when the lease has expired and gone to another worker.
type Heartbeat struct {
	ID uint64 `json:"id"`
}

// SeedReport is one finished seed. Failure is set only for a failing seed.
type SeedReport struct {
	Seed      uint64           `json:"seed"`
	TraceHash string           `json:"trace_hash"`
	Failure   *pappus.Failure  `json:"failure,omitempty"`
	Stat      metrics.SeedStat `json:"stat"`
}

// Report sends back every seed of one lease.
type Report struct {
	ID       uint64        `json:"id"`
	Worker   string        `json:"worker"`
	Seeds    []SeedReport  `json:"seeds"`
	LeaseRTT time.Duration `json:"lease_rtt"` // how long the worker waited for this lease: the cost of handing out work, seen from the worker
}

// ReportReply says how many seeds were new. A seed already reported, by a worker whose lease expired, is a duplicate.
type ReportReply struct {
	Accepted   int `json:"accepted"`
	Duplicates int `json:"duplicates"`
}
