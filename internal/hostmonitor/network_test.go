package hostmonitor

import (
	"testing"
	"time"
)

func TestByteRate(t *testing.T) {
	for _, tc := range []struct {
		name          string
		prev, cur     uint64
		dt            time.Duration
		want, epsilon float64
	}{
		{"one kilobyte per second", 1000, 3000, 2 * time.Second, 1000, 0},
		{"idle interface is zero, not unknown", 5000, 5000, 3 * time.Second, 0, 0},
		{"counter went backwards", 3000, 1000, 2 * time.Second, Unknown, 0},
		{"no time passed", 1000, 3000, 0, Unknown, 0},
		{"clock went backwards", 1000, 3000, -time.Second, Unknown, 0},
		{"fractional seconds", 0, 1500, 1500 * time.Millisecond, 1000, 1e-9},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := byteRate(tc.prev, tc.cur, tc.dt); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

// TestTrackerNetworks drives Tracker.Apply with a controlled clock and checks
// that every interface ends up with the expected rates.
func TestTrackerNetworks(t *testing.T) {
	var clock time.Time
	tr := NewTracker()
	tr.nets.now = func() time.Time { return clock }
	// apply advances the clock by step, applies the interfaces and compares
	// their rates, in order, with want.
	apply := func(step time.Duration, nets []Network, want [][2]float64) {
		t.Helper()
		clock = clock.Add(step)
		s := &Sample{Networks: nets}
		tr.Apply(s)
		if len(s.Networks) != len(want) {
			t.Fatalf("at +%v: got %d interfaces, want %d", clock, len(s.Networks), len(want))
		}
		for i, nic := range s.Networks {
			if nic.RX != want[i][0] || nic.TX != want[i][1] {
				t.Fatalf("at +%v: %s got rx=%v tx=%v, want %v", clock, nic.Name, nic.RX, nic.TX, want[i])
			}
		}
	}
	nic := func(name string, rx, tx uint64) Network {
		return Network{Name: name, RXBytes: rx, TXBytes: tx}
	}

	// The first sample only records a baseline.
	apply(0, []Network{nic("eth0", 1000, 500), nic("eth1", 0, 0)}, [][2]float64{{Unknown, Unknown}, {Unknown, Unknown}})
	// The second one reports the delta per second; an idle interface is 0.
	apply(2*time.Second, []Network{nic("eth0", 3000, 1000), nic("eth1", 0, 0)}, [][2]float64{{1000, 250}, {0, 0}})
	// RX went backwards (interface recreated) and is Unknown for that
	// direction only; TX still counts. eth1 is gone, tun0 is new and Unknown.
	apply(2*time.Second, []Network{nic("eth0", 10, 2000), nic("tun0", 0, 0)}, [][2]float64{{Unknown, 500}, {Unknown, Unknown}})
	// Both continue from the rebaseline, tun0 from its first reading.
	apply(2*time.Second, []Network{nic("eth0", 1010, 3000), nic("tun0", 0, 600)}, [][2]float64{{500, 500}, {0, 300}})
	// A sample without interfaces keeps the old baseline, so the next rates
	// span both intervals.
	apply(2*time.Second, nil, nil)
	apply(2*time.Second, []Network{nic("eth0", 2010, 5000), nic("tun0", 0, 1200)}, [][2]float64{{250, 500}, {0, 150}})
	// An interface that left the sample starts over when it returns.
	apply(2*time.Second, []Network{nic("eth1", 0, 0)}, [][2]float64{{Unknown, Unknown}})

	// Reset forgets the baselines; the same instant has no rate to report.
	tr.Reset()
	apply(2*time.Second, []Network{nic("eth0", 2010, 5000)}, [][2]float64{{Unknown, Unknown}})
	apply(2*time.Second, []Network{nic("eth0", 4010, 9000)}, [][2]float64{{1000, 2000}})
	apply(0, []Network{nic("eth0", 5010, 11000)}, [][2]float64{{Unknown, Unknown}})

	// The zero Tracker works without an injected clock, and nil is tolerated.
	var zero Tracker
	if zero.Apply(nil) {
		t.Fatal("nil sample reported a CPU delta")
	}
	for i := 0; i < 2; i++ {
		s := &Sample{Networks: []Network{nic("eth0", 1, 1)}}
		zero.Apply(s)
		if rx := s.Networks[0].RX; rx != Unknown && rx != 0 {
			t.Fatalf("zero Tracker: got rx=%v, want 0 or Unknown", rx)
		}
	}
}
