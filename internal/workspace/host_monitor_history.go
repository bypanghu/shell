package workspace

import "time"

// The horizontal axis is elapsed time, not sample number: SSH requests take
// variable time. An unavailable metric or failed poll is a gap, not zero.
const monitorHistoryWindow = 5 * time.Minute
const monitorHistoryLimit = int(monitorHistoryWindow/monitorInterval) + 2

type monitorPoint struct {
	at                       time.Time
	cpu, memory, gpu, rx, tx float64
	gpuIndex                 int
}

func missingMonitorPoint(at time.Time) monitorPoint {
	return monitorPoint{at: at, cpu: -1, memory: -1, gpu: -1, rx: -1, tx: -1}
}

func (m *sessionMonitor) record(r monitorReading) {
	p := missingMonitorPoint(r.at)
	if r.err == nil {
		p.cpu = r.sample.CPU.Percent
		p.rx, p.tx = monitorTotals(&r.sample)
		if len(r.sample.GPUs) > 0 {
			g := r.sample.GPUs[0]
			p.gpu, p.gpuIndex = g.Util, g.Index
		}
		if r.sample.Memory.Total > 0 && r.sample.Memory.Used >= 0 {
			p.memory = r.sample.Memory.Percent
		}
	}
	m.appendPoint(p)
	m.reading = r
}

func (m *sessionMonitor) appendPoint(p monitorPoint) {
	cutoff := p.at.Add(-monitorHistoryWindow)
	h := m.history
	for len(h) > 0 && (h[0].at.Before(cutoff) || len(h) >= monitorHistoryLimit) {
		h = h[1:]
	}
	m.history = append(h, p)
}
