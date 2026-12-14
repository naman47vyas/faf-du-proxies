package loadgen

import (
	"sort"
	"sync"
	"time"
)

var opNames = []string{"register", "heartbeat", "list", "get", "deregister"}

// OpSnapshot is a point-in-time latency/error summary for one operation.
type OpSnapshot struct {
	Op       string
	Count    int
	Errors   int64
	Min      time.Duration
	Avg      time.Duration
	P50      time.Duration
	P90      time.Duration
	P99      time.Duration
	Max      time.Duration
	Statuses map[int]int64
}

type opRecorder struct {
	mu        sync.Mutex
	latencies []time.Duration
	errors    int64
	statuses  map[int]int64
}

func newOpRecorder() *opRecorder {
	return &opRecorder{statuses: make(map[int]int64)}
}

func (r *opRecorder) record(d time.Duration, status int, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.latencies = append(r.latencies, d)
	r.statuses[status]++
	if err != nil || status == 0 || status >= 400 {
		r.errors++
	}
}

func (r *opRecorder) snapshot(op string) OpSnapshot {
	r.mu.Lock()
	defer r.mu.Unlock()

	n := len(r.latencies)
	statuses := make(map[int]int64, len(r.statuses))
	for k, v := range r.statuses {
		statuses[k] = v
	}
	snap := OpSnapshot{Op: op, Count: n, Errors: r.errors, Statuses: statuses}
	if n == 0 {
		return snap
	}

	sorted := make([]time.Duration, n)
	copy(sorted, r.latencies)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })

	var sum time.Duration
	for _, d := range sorted {
		sum += d
	}
	snap.Min = sorted[0]
	snap.Max = sorted[n-1]
	snap.Avg = sum / time.Duration(n)
	snap.P50 = percentile(sorted, 50)
	snap.P90 = percentile(sorted, 90)
	snap.P99 = percentile(sorted, 99)
	return snap
}

func percentile(sorted []time.Duration, p float64) time.Duration {
	if len(sorted) == 0 {
		return 0
	}
	idx := int(p / 100 * float64(len(sorted)-1))
	return sorted[idx]
}

// Stats aggregates latency/error data per operation across every goroutine.
type Stats struct {
	start time.Time
	ops   map[string]*opRecorder
}

func NewStats() *Stats {
	ops := make(map[string]*opRecorder, len(opNames))
	for _, name := range opNames {
		ops[name] = newOpRecorder()
	}
	return &Stats{start: time.Now(), ops: ops}
}

// Record stores one request's outcome under the given operation name.
func (s *Stats) Record(op string, d time.Duration, status int, err error) {
	r, ok := s.ops[op]
	if !ok {
		return
	}
	r.record(d, status, err)
}

// Snapshot returns a summary of every operation as of now.
func (s *Stats) Snapshot() []OpSnapshot {
	out := make([]OpSnapshot, 0, len(opNames))
	for _, name := range opNames {
		out = append(out, s.ops[name].snapshot(name))
	}
	return out
}

func (s *Stats) Elapsed() time.Duration {
	return time.Since(s.start)
}

// Total sums request counts across all operations in a snapshot.
func Total(snaps []OpSnapshot) (count int, errors int64) {
	for _, s := range snaps {
		count += s.Count
		errors += s.Errors
	}
	return
}
