package metrics

import (
	"github.com/prometheus/client_golang/prometheus"

	"github.com/xXLegionBinFrogXx/probeme-mothership/internal/host"
)

// Names and labels match node_exporter's cpu and cpufreq collectors.
var (
	descCPUInfo = prometheus.NewDesc(
		"node_cpu_info", "CPU information from /proc/cpuinfo.",
		[]string{"package", "core", "cpu", "vendor", "family", "model", "model_name", "microcode", "stepping", "cachesize"}, nil)
	descCPUScalingHz = prometheus.NewDesc(
		"node_cpu_scaling_frequency_hertz", "Current scaled CPU thread frequency in hertz.",
		[]string{"cpu"}, nil)
	descCPUScalingMinHz = prometheus.NewDesc(
		"node_cpu_scaling_frequency_min_hertz", "Minimum scaled CPU thread frequency in hertz.",
		[]string{"cpu"}, nil)
	descCPUScalingMaxHz = prometheus.NewDesc(
		"node_cpu_scaling_frequency_max_hertz", "Maximum scaled CPU thread frequency in hertz.",
		[]string{"cpu"}, nil)
	descCPUMinHz = prometheus.NewDesc(
		"node_cpu_frequency_min_hertz", "Minimum CPU thread frequency in hertz.",
		[]string{"cpu"}, nil)
	descCPUMaxHz = prometheus.NewDesc(
		"node_cpu_frequency_max_hertz", "Maximum CPU thread frequency in hertz.",
		[]string{"cpu"}, nil)
	descCPUCoreThrottles = prometheus.NewDesc(
		"node_cpu_core_throttles_total", "Number of times this CPU core has been throttled.",
		[]string{"package", "core"}, nil)
	descCPUPackageThrottles = prometheus.NewDesc(
		"node_cpu_package_throttles_total", "Number of times this CPU package has been throttled.",
		[]string{"package"}, nil)
)

func (c *Collector) collectCPUInfo(ch chan<- prometheus.Metric, info *host.CPUInfo) {
	if info == nil {
		return
	}
	cap := newHardwareCap("node_cpu_info", c.dropped)
	for _, cpu := range info.CPUs {
		if !cap.allow() {
			break
		}
		gauge(ch, descCPUInfo, 1, cpu.Package, cpu.Core, cpu.ID, cpu.Vendor, cpu.Family,
			cpu.Model, cpu.ModelName, cpu.Microcode, cpu.Stepping, cpu.CacheSize)
		// kHz → Hz; 0 = not exposed
		for _, f := range []struct {
			d   *prometheus.Desc
			khz uint64
		}{
			{descCPUScalingHz, cpu.Freq.ScalingCurKHz},
			{descCPUScalingMinHz, cpu.Freq.ScalingMinKHz},
			{descCPUScalingMaxHz, cpu.Freq.ScalingMaxKHz},
			{descCPUMinHz, cpu.Freq.MinKHz},
			{descCPUMaxHz, cpu.Freq.MaxKHz},
		} {
			if f.khz != 0 {
				gauge(ch, f.d, float64(f.khz)*1000, cpu.ID)
			}
		}
	}
	for _, t := range info.CoreThrottles {
		counter(ch, descCPUCoreThrottles, float64(t.Count), t.Package, t.Core)
	}
	for _, t := range info.PackageThrottles {
		counter(ch, descCPUPackageThrottles, float64(t.Count), t.Package)
	}
}
