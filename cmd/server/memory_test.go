package main

import "testing"

func TestCgroupLimit(t *testing.T) {
	tests := []struct {
		in   string
		want int64
		ok   bool
	}{
		{"2147483648\n", 2 << 30, true},
		{"max\n", 0, false}, // no limit
		{"", 0, false},
		{"abc", 0, false},
	}
	for _, tt := range tests {
		if got, ok := cgroupLimit([]byte(tt.in)); got != tt.want || ok != tt.ok {
			t.Errorf("cgroupLimit(%q) = %d, %v; want %d, %v", tt.in, got, ok, tt.want, tt.ok)
		}
	}
}

func TestMemTotal(t *testing.T) {
	meminfo := "MemTotal:        2014196 kB\nMemFree:          123456 kB\n"
	if got, want := memTotal([]byte(meminfo)), int64(2014196)<<10; got != want {
		t.Errorf("memTotal = %d, want %d", got, want)
	}
	if got := memTotal([]byte("nothing here\n")); got != 0 {
		t.Errorf("memTotal of junk = %d", got)
	}
}
