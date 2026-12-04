package metrics

import (
	"github.com/prometheus/client_golang/prometheus"

	"github.com/xXLegionBinFrogXx/probeme-mothership/internal/host"
)

// Names and labels match node_exporter's edac and zfs collectors.
var (
	descEDACCE = prometheus.NewDesc(
		"node_edac_correctable_errors_total", "Total correctable memory errors.",
		[]string{"controller"}, nil)
	descEDACUE = prometheus.NewDesc(
		"node_edac_uncorrectable_errors_total", "Total uncorrectable memory errors.",
		[]string{"controller"}, nil)
	descEDACCSRowCE = prometheus.NewDesc(
		"node_edac_csrow_correctable_errors_total", "Total correctable memory errors for this csrow.",
		[]string{"controller", "csrow"}, nil)
	descEDACCSRowUE = prometheus.NewDesc(
		"node_edac_csrow_uncorrectable_errors_total", "Total uncorrectable memory errors for this csrow.",
		[]string{"controller", "csrow"}, nil)

	descZpoolState = prometheus.NewDesc(
		"node_zfs_zpool_state", "kstat.zfs.misc.state",
		[]string{"zpool", "state"}, nil)
)

var zfsPoolStates = [...]string{"online", "degraded", "faulted", "offline", "removed", "unavail", "suspended"}

// arcStats rows export untyped as node_zfs_arc_<name>, like node_exporter.
var arcStats = []string{
	"size", "c", "c_min", "c_max", "data_size", "metadata_size",
	"hits", "misses", "demand_data_hits", "demand_data_misses",
	"l2_hits", "l2_misses", "l2_size", "memory_throttle_count",
}

var arcDescs = func() map[string]*prometheus.Desc {
	m := make(map[string]*prometheus.Desc, len(arcStats))
	for _, n := range arcStats {
		m[n] = prometheus.NewDesc("node_zfs_arc_"+n, "kstat.zfs.misc.arcstats."+n, nil, nil)
	}
	return m
}()

func (c *Collector) collectEDAC(ch chan<- prometheus.Metric, mcs []host.EDACController) {
	for _, mc := range mcs {
		counter(ch, descEDACCE, float64(mc.CE), mc.Controller)
		counter(ch, descEDACUE, float64(mc.UE), mc.Controller)
		for _, r := range mc.CSRows {
			counter(ch, descEDACCSRowCE, float64(r.CE), mc.Controller, r.CSRow)
			counter(ch, descEDACCSRowUE, float64(r.UE), mc.Controller, r.CSRow)
		}
	}
}

func (c *Collector) collectZFS(ch chan<- prometheus.Metric, z *host.ZFSStats) {
	if z == nil {
		return
	}
	for _, n := range arcStats {
		if v, ok := z.ARC[n]; ok {
			ch <- prometheus.MustNewConstMetric(arcDescs[n], prometheus.UntypedValue, float64(v))
		}
	}
	for _, p := range z.Pools {
		for _, st := range zfsPoolStates {
			v := 0.0
			if st == p.State {
				v = 1
			}
			gauge(ch, descZpoolState, v, p.Pool, st)
		}
	}
}
