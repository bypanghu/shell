package hostmonitor

import (
	"math"
	"testing"
)

func TestBusyPercent(t *testing.T) {
	for _, tc := range []struct {
		name          string
		prev, cur     Counters
		want, epsilon float64
	}{
		{"half busy", Counters{Total: 100, Busy: 20, Idle: 80}, Counters{Total: 300, Busy: 120, Idle: 180}, 50, 0},
		{"fully idle", Counters{Total: 100, Busy: 20, Idle: 80}, Counters{Total: 300, Busy: 20, Idle: 280}, 0, 0},
		{"same instant", Counters{Total: 100, Busy: 20, Idle: 80}, Counters{Total: 100, Busy: 20, Idle: 80}, Unknown, 0},
		{"counters went backwards", Counters{Total: 500, Busy: 100, Idle: 400}, Counters{Total: 30, Busy: 5, Idle: 25}, Unknown, 0},
		{"one third", Counters{Total: 3, Busy: 1, Idle: 2}, Counters{Total: 30, Busy: 10, Idle: 20}, 100.0 / 3, 1e-9},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := BusyPercent(tc.prev, tc.cur); math.Abs(got-tc.want) > tc.epsilon {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestTracker(t *testing.T) {
	tr := NewTracker()
	// apply checks one step of the sequence: whether a delta was expected and
	// which percent the sample should carry afterwards.
	apply := func(step string, c Counters, wantDelta bool, wantPercent float64) {
		t.Helper()
		s := &Sample{}
		s.CPU.Counters = c
		if got := tr.Apply(s); got != wantDelta || s.CPU.Percent != wantPercent {
			t.Fatalf("%s: got delta=%t percent=%v, want %t %v", step, got, s.CPU.Percent, wantDelta, wantPercent)
		}
	}

	// The first sample only records a baseline.
	apply("first sample", Counters{Total: 100, Busy: 20, Idle: 80}, false, Unknown)
	// The second one reports the delta since the first.
	apply("second sample", Counters{Total: 300, Busy: 120, Idle: 180}, true, 50)
	// A sample without counters neither reports a percentage nor loses the
	// baseline, so the next delta spans both intervals.
	apply("sample without counters", Counters{}, false, Unknown)
	apply("delta across gap", Counters{Total: 500, Busy: 220, Idle: 280}, true, 50)
	// Counters shrinking means the host rebooted: Unknown once, then a new baseline.
	apply("after reboot", Counters{Total: 40, Busy: 10, Idle: 30}, false, Unknown)
	apply("new baseline", Counters{Total: 100, Busy: 40, Idle: 60}, true, 50)

	// Reset forgets the baseline, and nil samples are tolerated.
	tr.Reset()
	apply("after reset", Counters{Total: 300, Busy: 120, Idle: 180}, false, Unknown)
	if tr.Apply(nil) {
		t.Fatal("nil sample reported a delta")
	}
}
