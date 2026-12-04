package probe

import (
	"context"
	"log/slog"
	"runtime"
	"sync/atomic"
	"time"

	"github.com/xXLegionBinFrogXx/probeme-mothership/internal/host"
	"github.com/xXLegionBinFrogXx/probeme-mothership/internal/provider"
)

const hostLabel = "host"

// Ticks never overlap: a timed-out collect keeps running and later ticks skip.
type Ticker struct {
	providers []*provider.Loaded
	host      *host.Reader
	buf       *provider.CBuffer
	pub       *Published
	self      *SelfMetrics
	interval  time.Duration
	timeout   time.Duration
	logger    *slog.Logger

	inFlight    atomic.Bool
	generation  atomic.Uint64
	lastCollect atomic.Pointer[chan struct{}]
}

func NewTicker(loaded []*provider.Loaded, hostReader *host.Reader, pub *Published, self *SelfMetrics,
	interval, timeout time.Duration, logger *slog.Logger,
) (*Ticker, error) {
	buf, err := provider.NewCBuffer()
	if err != nil {
		return nil, err
	}
	return &Ticker{
		providers: loaded,
		host:      hostReader,
		buf:       buf,
		pub:       pub,
		self:      self,
		interval:  interval,
		timeout:   timeout,
		logger:    logger,
	}, nil
}

func (t *Ticker) Run(ctx context.Context) {
	t.tickOnce()
	tk := time.NewTicker(t.interval)
	defer tk.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tk.C:
			t.tickOnce()
		}
	}
}

// Drain waits for an in-flight collect; providers must not be dlclosed under one.
func (t *Ticker) Drain(timeout time.Duration) bool {
	finished := t.lastCollect.Load()
	if finished == nil {
		return true
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-*finished:
		return true
	case <-timer.C:
		return false
	}
}

func (t *Ticker) tickOnce() {
	if !t.inFlight.CompareAndSwap(false, true) {
		t.self.Skipped.Inc()
		return
	}

	done := make(chan *host.Snapshot, 1)
	finished := make(chan struct{})
	t.lastCollect.Store(&finished)
	go func() {
		defer close(finished)
		done <- t.collect()
	}()

	timer := time.NewTimer(t.timeout)
	defer timer.Stop()
	select {
	case hs := <-done:
		t.publish(hs)
		t.inFlight.Store(false)
	case <-timer.C:
		t.self.Timeouts.Inc()
		t.logger.Warn("probe tick timed out; collect still running in background", "timeout", t.timeout)
		go func() {
			<-done
			t.inFlight.Store(false)
		}()
	}
}

func (t *Ticker) collect() *host.Snapshot {
	func() {
		// Some drivers (NVML) are thread-affine.
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		t.buf.Reset()
		for _, l := range t.providers {
			start := time.Now()
			err := l.Provider.CollectAll(t.buf)
			t.self.Duration.WithLabelValues(l.Provider.Name()).Set(time.Since(start).Seconds())
			if err != nil {
				t.self.Errors.WithLabelValues(l.Provider.Name()).Inc()
				t.logger.Warn("provider collect failed", "provider", l.Provider.Name(), "err", err)
			}
		}
	}()

	if t.host == nil {
		return nil
	}
	start := time.Now()
	hs, err := t.host.Collect()
	t.self.Duration.WithLabelValues(hostLabel).Set(time.Since(start).Seconds())
	if err != nil {
		t.self.Errors.WithLabelValues(hostLabel).Inc()
		t.logger.Debug("host collect partially failed", "err", err)
	}
	return hs
}

func (t *Ticker) publish(hs *host.Snapshot) {
	snap := t.buf.Snapshot()
	snap.Generation = t.generation.Add(1)
	snap.PublishedAt = time.Now()
	t.pub.Store(snap)
	if hs != nil {
		t.pub.StoreHost(hs)
	}
}
