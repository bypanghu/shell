package hostmonitor

// BusyPercent returns the busy share in percent between two readings of the
// same CPU counters. It is Unknown when no time passed between them or when
// the counters went backwards, which is what a reboot looks like.
func BusyPercent(prev, cur Counters) float64 {
	if cur.Total <= prev.Total || cur.Busy < prev.Busy || cur.Idle < prev.Idle {
		return Unknown
	}
	p := float64(cur.Busy-prev.Busy) / float64(cur.Total-prev.Total) * 100
	return min(max(p, 0), 100)
}

// Tracker turns consecutive samples of one host into CPU usage percentages
// and network rates. The first sample only records a baseline; percentages
// and rates appear from the second one on. Use one Tracker per host and keep
// it across polls.
type Tracker struct {
	prev    Counters
	started bool
	nets    netBaseline // interface byte counters, see network.go
}

func NewTracker() *Tracker { return &Tracker{} }

// Reset forgets the baselines, for example when the connection to the host was
// recreated. The next Apply will only record a baseline again.
func (t *Tracker) Reset() {
	t.prev, t.started = Counters{}, false
	t.nets.reset()
}

// Apply fills s.CPU.Percent from the delta since the previous Apply, the RX
// and TX rates of s.Networks likewise, and reports whether a CPU delta
// existed. Percent is Unknown when the sample has no CPU counters, and after
// a reboot, detected from the counters shrinking, the baseline starts over. A
// sample without counters keeps the old baseline, so the next one spans both
// intervals.
func (t *Tracker) Apply(s *Sample) bool {
	if s == nil {
		return false
	}
	t.nets.apply(s)
	switch {
	case s.CPU.Total == 0:
		s.CPU.Percent = Unknown
	case !t.started || s.CPU.Total < t.prev.Total:
		s.CPU.Percent = Unknown
		t.prev, t.started = s.CPU.Counters, true
	default:
		s.CPU.Percent = BusyPercent(t.prev, s.CPU.Counters)
		t.prev = s.CPU.Counters
	}
	return s.CPU.Percent != Unknown
}
