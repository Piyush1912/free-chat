package main

import (
	"bufio"
	"bytes"
	"log/slog"
	"os"
	"runtime/debug"
	"strconv"
	"strings"
)

// memoryShare is the part of the machine's memory the Go heap may grow to
// before the collector works harder. The rest is for the kernel's socket
// buffers and everything else on the box.
const memoryShare = 0.7

// tuneGC applies GC_PERCENT and MEMORY_LIMIT_MB. Go reads GOGC and
// GOMEMLIMIT only when the process starts, before .env is loaded, so the
// server sets them itself. In the load test (one core, Linux) GOGC 200 with
// a limit of 1,400 MB took 16,000 people from 1.5% failing to 0.2%, and
// capped memory at 1.43 GB where it had reached 2.2 GB: more than a 2 GB box
// has. limitMB 0 means 70% of the machine's (or the container's) memory, or
// no limit where that cannot be found (macOS).
func tuneGC(gcPercent, limitMB int) {
	debug.SetGCPercent(gcPercent)
	limit := int64(limitMB) << 20
	if limit == 0 {
		if total := machineMemory(); total > 0 {
			limit = int64(float64(total) * memoryShare)
		}
	}
	if limit > 0 {
		debug.SetMemoryLimit(limit)
	}
	slog.Info("garbage collector", "gc_percent", gcPercent, "memory_limit_mb", limit>>20)
}

// machineMemory is the memory this process may use, in bytes: the cgroup
// v2 limit if there is one, else the machine's total; 0 if neither can be
// read.
func machineMemory() int64 {
	if raw, err := os.ReadFile("/sys/fs/cgroup/memory.max"); err == nil {
		if n, ok := cgroupLimit(raw); ok {
			return n
		}
	}
	if raw, err := os.ReadFile("/proc/meminfo"); err == nil {
		return memTotal(raw)
	}
	return 0
}

// cgroupLimit reads memory.max: a number of bytes, or "max" for none.
func cgroupLimit(raw []byte) (int64, bool) {
	n, err := strconv.ParseInt(string(bytes.TrimSpace(raw)), 10, 64)
	return n, err == nil && n > 0
}

// memTotal reads MemTotal (in kB) from /proc/meminfo, in bytes.
func memTotal(raw []byte) int64 {
	sc := bufio.NewScanner(bytes.NewReader(raw))
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) >= 2 && fields[0] == "MemTotal:" {
			kb, err := strconv.ParseInt(fields[1], 10, 64)
			if err == nil {
				return kb << 10
			}
		}
	}
	return 0
}
