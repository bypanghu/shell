package workspace

import (
	"bytes"
	"context"
	"errors"
	"time"

	"cyros.com/shell/internal/hostmonitor"
)

type monitorReading struct {
	sample hostmonitor.Sample
	at     time.Time
	err    error
}

func pollHost(ctx context.Context, run monitorRunner, publish func(monitorReading)) {
	tracker := hostmonitor.NewTracker()
	for ctx.Err() == nil {
		request, cancel := context.WithTimeout(ctx, 12*time.Second)
		data, err := run(request, hostmonitor.RemoteCommand)
		cancel()
		if ctx.Err() != nil {
			return
		}
		r := monitorReading{err: err}
		if r.err == nil {
			r.sample, r.err = hostmonitor.Parse(bytes.NewReader(data))
			if r.err == nil {
				tracker.Apply(&r.sample)
			}
		}
		if r.err != nil {
			tracker.Reset()
		}
		r.at = time.Now()
		publish(r)
		if errors.Is(r.err, hostmonitor.ErrNotLinux) {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(monitorInterval):
		}
	}
}
