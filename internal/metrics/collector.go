package metrics

import (
	"github.com/prometheus/client_golang/prometheus"

	"github.com/xXLegionBinFrogXx/probeme-mothership/internal/probe"
)

type Collector struct {
	pub     *probe.Published
	filters Filters
	dropped *prometheus.CounterVec
}

func NewCollector(pub *probe.Published, filters Filters, dropped *prometheus.CounterVec) *Collector {
	return &Collector{pub: pub, filters: filters, dropped: dropped}
}

var providerDescs = []*prometheus.Desc{
	descCPUSeconds,
	descMemTotal, descMemFree, descMemAvailable, descMemBuffers, descMemCached,
	descMemSwapTotal, descMemSwapFree,
	descLoad1, descLoad5, descLoad15, descBootTime,
	descFSSize, descFSFree, descFSAvail, descFSFiles, descFSFilesFree, descFSReadonly,
	descDiskReadsCompleted, descDiskReadBytes, descDiskReadTime,
	descDiskWritesCompleted, descDiskWrittenBytes, descDiskWriteTime,
	descDiskIONow, descDiskIOTime,
	descNetRxBytes, descNetRxPackets, descNetRxErrs, descNetRxDrop,
	descNetTxBytes, descNetTxPackets, descNetTxErrs, descNetTxDrop,
	descThermalZoneTemp,
	descGPUTemp, descGPUPower, descGPUSMClock, descGPUUtil, descGPUPstate,
}

var hostDescs = []*prometheus.Desc{
	descCPUInfo, descCPUScalingHz, descCPUScalingMinHz, descCPUScalingMaxHz,
	descCPUMinHz, descCPUMaxHz, descCPUCoreThrottles, descCPUPackageThrottles,
	descHwmonChipNames, descHwmonSensorLabel,
	descHwmonTemp, descHwmonTempMax, descHwmonTempCrit, descHwmonTempAlrm, descHwmonTempCrAl,
	descHwmonFan, descHwmonFanMin, descHwmonFanAlrm, descHwmonFanFault,
	descHwmonIn, descHwmonInMin, descHwmonInMax, descHwmonInAlrm,
	descHwmonPower, descHwmonPowerAvg,
	descEDACCE, descEDACUE, descEDACCSRowCE, descEDACCSRowUE,
	descZpoolState,
	descSmartDevice, descSmartExit, descSmartStatus, descSmartTemp, descSmartPowerOn,
	descSmartPowerCycles, descSmartRotation, descSmartCapacity, descSmartErrorLog,
	descSmartGrownDefects, descSmartAttribute,
	descNVMePercentUsed, descNVMeSpare, descNVMeSpareThreshold, descNVMeCritical,
	descNVMeMediaErrors, descNVMeErrLog, descNVMeUnsafeShutdowns, descNVMeBytesRead, descNVMeBytesWritten,
	descPoolHealth, descPoolSize, descPoolAllocated, descPoolFree, descPoolFreeing, descPoolLeaked,
	descPoolFrag, descPoolCapacity, descPoolDedup, descPoolReadonly,
	descVdevHealth, descVdevErrors, descPoolDataErrors, descPoolScanActive, descPoolScanErrors, descPoolScanEnd,
}

func (c *Collector) Describe(ch chan<- *prometheus.Desc) {
	for _, d := range providerDescs {
		ch <- d
	}
	for _, d := range hostDescs {
		ch <- d
	}
	for _, n := range arcStats {
		ch <- arcDescs[n]
	}
}

func (c *Collector) Collect(ch chan<- prometheus.Metric) {
	if s := c.pub.Load(); s != nil {
		c.collectCPU(ch, s)
		c.collectMemory(ch, s)
		c.collectLoad(ch, s)
		c.collectUptime(ch, s)
		c.collectFilesystem(ch, s)
		c.collectDisk(ch, s)
		c.collectNetDev(ch, s)
		c.collectThermal(ch, s)
		c.collectGPU(ch, s)
	}
	if h := c.pub.Host(); h != nil {
		c.collectCPUInfo(ch, h.CPU)
		c.collectHwmon(ch, h.Hwmon)
		c.collectEDAC(ch, h.EDAC)
		c.collectZFS(ch, h.ZFS)
	}
	c.collectSmart(ch, c.pub.Smart())
	c.collectZpool(ch, c.pub.Zpool())
}

func gauge(ch chan<- prometheus.Metric, d *prometheus.Desc, v float64, labels ...string) {
	ch <- prometheus.MustNewConstMetric(d, prometheus.GaugeValue, v, labels...)
}

func counter(ch chan<- prometheus.Metric, d *prometheus.Desc, v float64, labels ...string) {
	ch <- prometheus.MustNewConstMetric(d, prometheus.CounterValue, v, labels...)
}
