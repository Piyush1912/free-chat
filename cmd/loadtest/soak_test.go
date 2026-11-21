package main

import "testing"

func TestNextTrial(t *testing.T) {
	cfg := soakConfig{from: 1000, to: 16000, step: 100}
	tests := []struct{ pass, fail, want int }{
		{0, 0, 1000},       // start
		{1000, 0, 2000},    // passing: double
		{8000, 0, 16000},   // capped at to
		{16000, 0, 0},      // passed the largest: done
		{2000, 4000, 3000}, // bisect
		{2000, 2500, 2200}, // midpoint rounded down to the step
		{2400, 2500, 0},    // within a step: done
		{0, 1000, 500},     // even the first failed
	}
	for _, tt := range tests {
		if got := nextTrial(cfg, tt.pass, tt.fail); got != tt.want {
			t.Errorf("nextTrial(pass %d, fail %d) = %d, want %d", tt.pass, tt.fail, got, tt.want)
		}
	}
}

func TestFailRate(t *testing.T) {
	tr := trial{connects: 990, connectFailed: 10, sent: 9000, dropped: 20, lost: 30, slow: 40}
	if got, want := tr.failRate(), float64(10+20+30+40)/float64(990+10+9000); got != want {
		t.Errorf("failRate = %v, want %v", got, want)
	}
}
