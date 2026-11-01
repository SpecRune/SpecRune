package cli

import (
	"sort"
	"time"
)

// hookPerformanceSample is deliberately process-local. It is a diagnostic
// value, not part of the hook wire response and is never retained by the
// bridge between calls.
type hookPerformanceSample struct {
	Method   string
	Total    time.Duration
	Build    time.Duration
	Render   time.Duration
	Snapshot time.Duration
	Startup  time.Duration
	Budget   time.Duration
	Outcome  string
	Fallback bool
}

type hookStageDurations struct {
	Build    time.Duration
	Render   time.Duration
	Snapshot time.Duration
}

type performancePercentiles struct {
	Empty bool
	P50   time.Duration
	P95   time.Duration
}

// percentileNearestRank uses the nearest-rank definition. It copies before
// sorting so callers can safely reuse their sample slice.
func percentileNearestRank(samples []time.Duration) performancePercentiles {
	if len(samples) == 0 {
		return performancePercentiles{Empty: true}
	}
	values := append([]time.Duration(nil), samples...)
	sort.Slice(values, func(i, j int) bool { return values[i] < values[j] })
	rank := func(percent int) time.Duration {
		index := (len(values)*percent + 99) / 100
		return values[index-1]
	}
	return performancePercentiles{P50: rank(50), P95: rank(95)}
}

type hookPerformanceStats struct {
	Samples []hookPerformanceSample
}

const maxHookPerformanceSamples = 1024

func (s *hookPerformanceStats) Add(sample hookPerformanceSample) {
	// Statistics are diagnostic only; never let a long-lived test/debug caller
	// turn them into an unbounded history.
	if len(s.Samples) == maxHookPerformanceSamples {
		copy(s.Samples, s.Samples[1:])
		s.Samples[len(s.Samples)-1] = sample
		return
	}
	s.Samples = append(s.Samples, sample)
}

func (s *hookPerformanceStats) TotalPercentiles() performancePercentiles {
	values := make([]time.Duration, 0, len(s.Samples))
	for _, sample := range s.Samples {
		values = append(values, sample.Total)
	}
	return percentileNearestRank(values)
}
