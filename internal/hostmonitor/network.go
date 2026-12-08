package hostmonitor

import "time"

// netCounters are the cumulative byte counters of one interface as the
// previous sample reported them.
type netCounters struct{ rx, tx uint64 }

// netBaseline is what Tracker remembers of the interfaces between two samples.
// The elapsed time comes from the local clock: between two polls it is the
// interval plus transport jitter, while remote uptime is only known in whole
// seconds. now can be replaced so tests can move the clock; nil means time.Now.
type netBaseline struct {
	prev map[string]netCounters // by interface name
	at   time.Time              // local time of the sample prev comes from
	now  func() time.Time
}

func (n *netBaseline) reset() {
	n.prev, n.at = nil, time.Time{}
}

func (n *netBaseline) clock() time.Time {
	if n.now != nil {
		return n.now()
	}
	return time.Now()
}

// apply fills RX and TX of every interface in s with the rate since the
// previous sample, in bytes per second. Interfaces are matched by name. The
// first sample, the first one after reset, and the first one an interface
// appears in carry Unknown: they only record a baseline. A counter that went
// backwards, as after a reboot or when an interface was recreated under the
// same name, is Unknown for that direction once and starts over. A sample
// without interfaces keeps the old baseline, so the next rates span both
// intervals.
func (n *netBaseline) apply(s *Sample) {
	if len(s.Networks) == 0 {
		return
	}
	at := n.clock()
	dt := at.Sub(n.at) // only read for interfaces that have a baseline
	cur := make(map[string]netCounters, len(s.Networks))
	for i := range s.Networks {
		nic := &s.Networks[i]
		nic.RX, nic.TX = Unknown, Unknown
		if prev, ok := n.prev[nic.Name]; ok {
			nic.RX = byteRate(prev.rx, nic.RXBytes, dt)
			nic.TX = byteRate(prev.tx, nic.TXBytes, dt)
		}
		cur[nic.Name] = netCounters{nic.RXBytes, nic.TXBytes}
	}
	n.prev, n.at = cur, at
}

// byteRate is the per-second growth of a cumulative byte counter over dt, or
// Unknown when the counter went backwards or no time passed.
func byteRate(prev, cur uint64, dt time.Duration) float64 {
	if cur < prev || dt <= 0 {
		return Unknown
	}
	return float64(cur-prev) / dt.Seconds()
}
