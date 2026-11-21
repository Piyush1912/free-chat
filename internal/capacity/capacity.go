// Package capacity watches how close Drift is to the most people it was
// measured to hold. The number comes from a soak test (go run
// ./cmd/loadtest -soak): the largest crowd kept for five minutes with
// under 1% of requests failing. The monitor compares the live room to it
// and watches the failure rate the same test uses, so an alert means the
// server is where the test saw it start to break.
package capacity

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"time"
)

// Sample is the server's cumulative counts at one moment.
type Sample struct {
	Online int
	// Requests are connection attempts and lines sent; Failures are failed
	// connections, listeners dropped as too slow, and lines the database
	// writer had to drop. Both only grow.
	Requests, Failures int64
}

// Levels, in order of urgency.
const (
	LevelOK       = "ok"
	LevelWarning  = "warning"
	LevelCritical = "critical"
)

// Thresholds. The soak test's bar is under 1% failing at capacity, so
// reaching it is critical and 80% of it is the time to act.
const (
	warnShare     = 0.8
	warnFailure   = 0.005
	criticalShare = 1.0
	critFailure   = 0.01
)

// Status is the monitor's latest view.
type Status struct {
	Online      int     `json:"online"`
	Peak        int     `json:"peak"`
	Capacity    int     `json:"capacity"`
	Utilization float64 `json:"utilization"`  // online / capacity
	FailureRate float64 `json:"failure_rate"` // over the last window
	Level       string  `json:"level"`
}

// minWindowRequests is the traffic a window needs before its failure rate
// can raise the level. A quiet room is noise: one refused connection out of
// four requests read as 25% failing and paged someone for nothing.
const minWindowRequests = 200

// windowSamples is how many samples the failure rate is measured over: a
// minute at the 10-second interval main uses.
const windowSamples = 7

// Monitor samples the server on a fixed interval. Samples live in a ring
// of windowSamples, so the rate over the last minute is the newest minus
// the oldest, with no allocation per tick.
type Monitor struct {
	capacity int
	sample   func() Sample

	mu     sync.RWMutex
	ring   [windowSamples]Sample
	filled int // how many slots hold a sample, up to windowSamples
	next   int // the slot the next sample goes in
	status Status
}

// New watches a server measured to hold capacity people; 0 turns the
// capacity alerts off but still reports the failure rate.
func New(capacity int, sample func() Sample) *Monitor {
	return &Monitor{capacity: capacity, sample: sample, status: Status{Capacity: capacity, Level: LevelOK}}
}

// Run samples every interval until ctx ends.
func (m *Monitor) Run(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		m.Observe(m.sample())
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Observe records s and logs when the level changes.
func (m *Monitor) Observe(s Sample) {
	m.mu.Lock()
	m.ring[m.next] = s
	m.next = (m.next + 1) % windowSamples
	m.filled = min(m.filled+1, windowSamples)
	oldest := m.ring[(m.next+windowSamples-m.filled)%windowSamples]
	prev := m.status
	st := Status{Online: s.Online, Peak: max(prev.Peak, s.Online), Capacity: m.capacity,
		FailureRate: failureRate(oldest, s)}
	if m.capacity > 0 {
		st.Utilization = float64(s.Online) / float64(m.capacity)
	}
	alarming := st.FailureRate
	if s.Requests-oldest.Requests < minWindowRequests {
		alarming = 0 // still shown in Status, but too few requests to page on
	}
	st.Level = level(st.Utilization, alarming)
	m.status = st
	m.mu.Unlock()

	if st.Level == prev.Level {
		return
	}
	attrs := []any{"online", st.Online, "capacity", st.Capacity,
		"utilization", fmt.Sprintf("%.0f%%", st.Utilization*100), "failure_rate", fmt.Sprintf("%.2f%%", st.FailureRate*100)}
	switch st.Level {
	case LevelCritical:
		slog.Error("capacity critical: at the measured limit or failing over 1%", attrs...)
	case LevelWarning:
		slog.Warn("capacity warning: over 80% of the measured limit or failing over 0.5%", attrs...)
	default:
		slog.Info("capacity back to normal", attrs...)
	}
}

// Status is the latest view.
func (m *Monitor) Status() Status {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.status
}

// failureRate is the share of requests between two samples that failed.
func failureRate(from, to Sample) float64 {
	req, failed := to.Requests-from.Requests, to.Failures-from.Failures
	if failed <= 0 {
		return 0
	}
	// Failures with few requests (a quiet room losing listeners) still
	// count: the rate is capped at 1, never hidden as 0.
	return min(1, float64(failed)/float64(max(req, 1)))
}

func level(utilization, failureRate float64) string {
	switch {
	case utilization >= criticalShare || failureRate >= critFailure:
		return LevelCritical
	case utilization >= warnShare || failureRate >= warnFailure:
		return LevelWarning
	}
	return LevelOK
}

// WriteMetrics writes the status in Prometheus text format, for a scraper
// such as Prometheus or Grafana Agent.
func (m *Monitor) WriteMetrics(w io.Writer, s Sample) error {
	st := m.Status()
	levels := map[string]int{LevelOK: 0, LevelWarning: 1, LevelCritical: 2}
	_, err := fmt.Fprintf(w, `# HELP drift_online People connected right now.
# TYPE drift_online gauge
drift_online %d
# HELP drift_online_peak Most people connected at once since start.
# TYPE drift_online_peak gauge
drift_online_peak %d
# HELP drift_capacity People the server was measured to hold for 5 minutes with under 1%% failing.
# TYPE drift_capacity gauge
drift_capacity %d
# HELP drift_utilization Online divided by capacity.
# TYPE drift_utilization gauge
drift_utilization %g
# HELP drift_failure_ratio Failed share of requests over the last minute.
# TYPE drift_failure_ratio gauge
drift_failure_ratio %g
# HELP drift_capacity_level 0 ok, 1 warning, 2 critical.
# TYPE drift_capacity_level gauge
drift_capacity_level %d
# HELP drift_requests_total Connection attempts and lines sent.
# TYPE drift_requests_total counter
drift_requests_total %d
# HELP drift_failures_total Failed connections, dropped listeners and dropped stores.
# TYPE drift_failures_total counter
drift_failures_total %d
`, s.Online, st.Peak, st.Capacity, st.Utilization, st.FailureRate, levels[st.Level], s.Requests, s.Failures)
	return err
}
