package capacity

import (
	"strings"
	"testing"
)

func TestLevel(t *testing.T) {
	tests := []struct {
		util, fail float64
		want       string
	}{
		{0.5, 0, LevelOK},
		{0.8, 0, LevelWarning},
		{0.5, 0.005, LevelWarning},
		{1.0, 0, LevelCritical},
		{0.2, 0.01, LevelCritical},
	}
	for _, tt := range tests {
		if got := level(tt.util, tt.fail); got != tt.want {
			t.Errorf("level(%v, %v) = %s, want %s", tt.util, tt.fail, got, tt.want)
		}
	}
}

// The failure rate covers the last window only: an old burst of failures
// stops counting once it slides out.
func TestFailureRateSlides(t *testing.T) {
	m := New(1000, nil)
	m.Observe(Sample{Online: 100})
	m.Observe(Sample{Online: 100, Requests: 1000, Failures: 50}) // a burst: 5%
	if st := m.Status(); st.Level != LevelCritical || st.FailureRate != 0.05 {
		t.Fatalf("during the burst: %+v", st)
	}
	req, fail := int64(1000), int64(50)
	for i := 2; i < 2+windowSamples; i++ {
		req += 1000
		m.Observe(Sample{Online: 100, Requests: req, Failures: fail})
	}
	if st := m.Status(); st.FailureRate != 0 || st.Level != LevelOK {
		t.Fatalf("after the burst slid out: %+v", st)
	}
}

func TestUtilizationAndPeak(t *testing.T) {
	m := New(1000, nil)
	m.Observe(Sample{Online: 850})
	m.Observe(Sample{Online: 300})
	st := m.Status()
	if st.Peak != 850 || st.Utilization != 0.3 || st.Level != LevelOK {
		t.Fatalf("status = %+v", st)
	}
	m.Observe(Sample{Online: 1000})
	if m.Status().Level != LevelCritical {
		t.Fatal("at capacity is critical")
	}
	if New(0, nil).Status().Level != LevelOK {
		t.Fatal("no capacity set: never alerts on size")
	}
}

func TestWriteMetrics(t *testing.T) {
	m := New(2000, nil)
	s := Sample{Online: 500, Requests: 10, Failures: 1}
	m.Observe(s)
	var b strings.Builder
	if err := m.WriteMetrics(&b, s); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"drift_online 500", "drift_capacity 2000", "drift_utilization 0.25", "drift_capacity_level 0", "drift_failures_total 1"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("metrics missing %q", want)
		}
	}
}

// Failures in a window without requests still show, capped at 100%.
func TestFailureRateWithoutRequests(t *testing.T) {
	if got := failureRate(Sample{Requests: 10, Failures: 0}, Sample{Requests: 10, Failures: 3}); got != 1 {
		t.Errorf("failureRate = %v, want 1", got)
	}
	if got := failureRate(Sample{}, Sample{Requests: 50}); got != 0 {
		t.Errorf("failureRate = %v, want 0", got)
	}
}

// A quiet window shows its failure rate but does not raise the level: a
// handful of refused connections is noise, not a server falling over.
func TestQuietWindowDoesNotAlert(t *testing.T) {
	m := New(1000, nil)
	m.Observe(Sample{Online: 3})
	m.Observe(Sample{Online: 3, Requests: 4, Failures: 1})
	if st := m.Status(); st.Level != LevelOK || st.FailureRate != 0.25 {
		t.Fatalf("quiet window: %+v", st)
	}
	m.Observe(Sample{Online: 3, Requests: 4 + minWindowRequests, Failures: 20})
	if st := m.Status(); st.Level != LevelCritical {
		t.Fatalf("busy window failing 10%%: %+v", st)
	}
}
