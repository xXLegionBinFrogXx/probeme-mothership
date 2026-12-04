package probe

import (
	"context"
	"log/slog"
	"time"

	"github.com/xXLegionBinFrogXx/probeme-mothership/internal/host"
)

// Poller runs a slow collector (smartctl, zpool) off the probe tick.
type Poller struct {
	name     string
	interval time.Duration
	poll     func(context.Context) error
	self     *SelfMetrics
	logger   *slog.Logger
}

func (p *Poller) Run(ctx context.Context) {
	tk := time.NewTicker(p.interval)
	defer tk.Stop()
	for {
		start := time.Now()
		err := p.poll(ctx)
		p.self.Duration.WithLabelValues(p.name).Set(time.Since(start).Seconds())
		if err != nil && ctx.Err() == nil {
			p.self.Errors.WithLabelValues(p.name).Inc()
			p.logger.Warn("poll failed", "collector", p.name, "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tk.C:
		}
	}
}

func NewSmartPoller(s *host.Smartctl, pub *Published, self *SelfMetrics, interval time.Duration, logger *slog.Logger) *Poller {
	return &Poller{
		name:     "smartctl",
		interval: interval,
		self:     self,
		logger:   logger,
		poll: func(ctx context.Context) error {
			snap, err := s.Collect(ctx, pub.Smart())
			if snap != nil {
				pub.StoreSmart(snap)
			}
			return err
		},
	}
}

func NewZpoolPoller(z *host.Zpool, pub *Published, self *SelfMetrics, interval time.Duration, logger *slog.Logger) *Poller {
	return &Poller{
		name:     "zpool",
		interval: interval,
		self:     self,
		logger:   logger,
		poll: func(ctx context.Context) error {
			snap, err := z.Collect(ctx)
			if snap != nil {
				pub.StoreZpool(snap)
			}
			return err
		},
	}
}
