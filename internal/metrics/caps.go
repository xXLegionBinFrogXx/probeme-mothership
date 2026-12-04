package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
)

const (
	// per-family entry cap; drops bump pme_series_dropped_total{family}
	MaxSeriesPerFamily = 256
	// hardware-bounded families (CPUs, sensors, drives) outgrow 256 on big servers
	maxHardwareEntries = 8192
)

type familyCap struct {
	family    string
	remaining int
	dropped   *prometheus.CounterVec
}

func newFamilyCap(family string, dropped *prometheus.CounterVec) *familyCap {
	return &familyCap{family: family, remaining: MaxSeriesPerFamily, dropped: dropped}
}

func newHardwareCap(family string, dropped *prometheus.CounterVec) *familyCap {
	return &familyCap{family: family, remaining: maxHardwareEntries, dropped: dropped}
}

func (c *familyCap) allow() bool {
	if c.remaining <= 0 {
		c.dropped.WithLabelValues(c.family).Inc()
		return false
	}
	c.remaining--
	return true
}
