package metrics

import (
	"strconv"
	"strings"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/xXLegionBinFrogXx/probeme-mothership/internal/host"
)

// Names follow smartctl_exporter and zfs_exporter; vdev/scan series are additions.
var (
	devLabel = []string{"device"}

	descSmartDevice = prometheus.NewDesc("smartctl_device", "Device info",
		[]string{"device", "interface", "protocol", "model_family", "model_name", "serial_number", "firmware_version", "form_factor"}, nil)
	descSmartExit = prometheus.NewDesc("smartctl_device_smartctl_exit_status",
		"Exit status of smartctl on device (bit 3: failing, 4: prefail attribute at threshold, 6: error log, 7: self-test errors)", devLabel, nil)
	descSmartStatus = prometheus.NewDesc("smartctl_device_smart_status",
		"General smart status (1 passed, 0 failed)", devLabel, nil)
	descSmartTemp = prometheus.NewDesc("smartctl_device_temperature",
		"Device temperature celsius", []string{"device", "temperature_type"}, nil)
	descSmartPowerOn = prometheus.NewDesc("smartctl_device_power_on_seconds",
		"Device power on seconds", devLabel, nil)
	descSmartPowerCycles = prometheus.NewDesc("smartctl_device_power_cycle_count",
		"Device power cycle count", devLabel, nil)
	descSmartRotation = prometheus.NewDesc("smartctl_device_rotation_rate",
		"Device rotation rate (RPM); absent for SSD/NVMe", devLabel, nil)
	descSmartCapacity = prometheus.NewDesc("smartctl_device_capacity_bytes",
		"Device capacity in bytes", devLabel, nil)
	descSmartErrorLog = prometheus.NewDesc("smartctl_device_error_log_count",
		"Device SMART error log count", []string{"device", "error_log_type"}, nil)
	descSmartGrownDefects = prometheus.NewDesc("smartctl_scsi_grown_defect_list",
		"Device SCSI grown defect list counter", devLabel, nil)
	descSmartAttribute = prometheus.NewDesc("smartctl_device_attribute", "Device attributes",
		[]string{"device", "attribute_name", "attribute_flags_short", "attribute_value_type", "attribute_id"}, nil)

	descNVMePercentUsed = prometheus.NewDesc("smartctl_device_percentage_used",
		"Device write percentage used", devLabel, nil)
	descNVMeSpare = prometheus.NewDesc("smartctl_device_available_spare",
		"Normalized percentage (0 to 100%) of the remaining spare capacity available", devLabel, nil)
	descNVMeSpareThreshold = prometheus.NewDesc("smartctl_device_available_spare_threshold",
		"Available spare threshold (normalized percentage)", devLabel, nil)
	descNVMeCritical = prometheus.NewDesc("smartctl_device_critical_warning",
		"NVMe critical warning bitmask (0 = none)", devLabel, nil)
	descNVMeMediaErrors = prometheus.NewDesc("smartctl_device_media_errors",
		"Unrecovered data integrity errors", devLabel, nil)
	descNVMeErrLog = prometheus.NewDesc("smartctl_device_num_err_log_entries",
		"Error Information log entries over the life of the controller", devLabel, nil)
	descNVMeUnsafeShutdowns = prometheus.NewDesc("smartctl_device_unsafe_shutdowns",
		"Unsafe shutdowns (power loss without shutdown notification)", devLabel, nil)
	descNVMeBytesRead = prometheus.NewDesc("smartctl_device_bytes_read",
		"Bytes read as counted by the device", devLabel, nil)
	descNVMeBytesWritten = prometheus.NewDesc("smartctl_device_bytes_written",
		"Bytes written as counted by the device", devLabel, nil)

	poolLabel = []string{"pool"}

	descPoolHealth = prometheus.NewDesc("zfs_pool_health",
		"Health status code for the pool [0: ONLINE, 1: DEGRADED, 2: FAULTED, 3: OFFLINE, 4: UNAVAIL, 5: REMOVED, 6: SUSPENDED].", poolLabel, nil)
	descPoolSize      = prometheus.NewDesc("zfs_pool_size_bytes", "Total size in bytes of the storage pool.", poolLabel, nil)
	descPoolAllocated = prometheus.NewDesc("zfs_pool_allocated_bytes", "Amount of storage in bytes used within the pool.", poolLabel, nil)
	descPoolFree      = prometheus.NewDesc("zfs_pool_free_bytes", "The amount of free space in bytes available in the pool.", poolLabel, nil)
	descPoolFreeing   = prometheus.NewDesc("zfs_pool_freeing_bytes", "Space in bytes remaining to be freed after dataset/snapshot destruction.", poolLabel, nil)
	descPoolLeaked    = prometheus.NewDesc("zfs_pool_leaked_bytes", "Number of leaked bytes in the pool.", poolLabel, nil)
	descPoolFrag      = prometheus.NewDesc("zfs_pool_fragmentation_ratio", "The fragmentation ratio of the pool.", poolLabel, nil)
	descPoolCapacity  = prometheus.NewDesc("zfs_pool_capacity_ratio", "Ratio of pool space used.", poolLabel, nil)
	descPoolDedup     = prometheus.NewDesc("zfs_pool_deduplication_ratio", "The ratio of deduplicated size vs undeduplicated size for data in this pool.", poolLabel, nil)
	descPoolReadonly  = prometheus.NewDesc("zfs_pool_readonly", "Read-only status of the pool [0: read-write, 1: read-only].", poolLabel, nil)

	descVdevHealth = prometheus.NewDesc("zfs_pool_vdev_health",
		"Health status code of a vdev (same codes as zfs_pool_health).", []string{"pool", "vdev"}, nil)
	descVdevErrors = prometheus.NewDesc("zfs_pool_vdev_errors",
		"Vdev I/O error counters since the last zpool clear or import.", []string{"pool", "vdev", "type"}, nil)
	descPoolDataErrors = prometheus.NewDesc("zfs_pool_data_errors",
		"Permanent data errors reported by zpool status.", poolLabel, nil)
	descPoolScanActive = prometheus.NewDesc("zfs_pool_scan_in_progress",
		"1 while a scrub or resilver is running.", []string{"pool", "function"}, nil)
	descPoolScanErrors = prometheus.NewDesc("zfs_pool_scan_errors",
		"Errors found by the last completed scrub or resilver.", []string{"pool", "function"}, nil)
	descPoolScanEnd = prometheus.NewDesc("zfs_pool_scan_end_timestamp_seconds",
		"Completion time of the last scrub or resilver.", []string{"pool", "function"}, nil)
)

var zfsHealthCodes = map[string]float64{
	"ONLINE": 0, "DEGRADED": 1, "FAULTED": 2, "OFFLINE": 3, "UNAVAIL": 4, "REMOVED": 5, "SUSPENDED": 6,
}

func (c *Collector) collectSmart(ch chan<- prometheus.Metric, s *host.SmartSnapshot) {
	if s == nil {
		return
	}
	cap := newHardwareCap("smartctl", c.dropped)
	for _, d := range s.Devices {
		if !cap.allow() {
			return
		}
		dev := d.Device
		gauge(ch, descSmartExit, float64(d.ExitStatus), dev)
		if !d.Read {
			continue
		}
		gauge(ch, descSmartDevice, 1, dev, d.Interface, d.Protocol, d.ModelFamily, d.ModelName, d.Serial, d.Firmware, d.FormFactor)
		if d.SmartPassed != nil {
			gauge(ch, descSmartStatus, boolFloat(*d.SmartPassed), dev)
		}
		if d.TemperatureC != nil {
			gauge(ch, descSmartTemp, float64(*d.TemperatureC), dev, "current")
		}
		if d.PowerOnHours != nil {
			// hours → seconds
			counter(ch, descSmartPowerOn, float64(*d.PowerOnHours)*3600, dev)
		}
		if d.PowerCycles != nil {
			counter(ch, descSmartPowerCycles, float64(*d.PowerCycles), dev)
		}
		if d.RotationRate != nil {
			gauge(ch, descSmartRotation, float64(*d.RotationRate), dev)
		}
		if d.CapacityBytes != 0 {
			gauge(ch, descSmartCapacity, float64(d.CapacityBytes), dev)
		}
		if d.ErrorLogCount != nil {
			gauge(ch, descSmartErrorLog, float64(*d.ErrorLogCount), dev, "summary")
		}
		if d.SCSIGrownDefects != nil {
			gauge(ch, descSmartGrownDefects, float64(*d.SCSIGrownDefects), dev)
		}
		for _, a := range d.Attributes {
			id := strconv.Itoa(a.ID)
			gauge(ch, descSmartAttribute, float64(a.Value), dev, a.Name, a.FlagsShort, "value", id)
			gauge(ch, descSmartAttribute, float64(a.Worst), dev, a.Name, a.FlagsShort, "worst", id)
			gauge(ch, descSmartAttribute, float64(a.Thresh), dev, a.Name, a.FlagsShort, "thresh", id)
			gauge(ch, descSmartAttribute, float64(a.Raw), dev, a.Name, a.FlagsShort, "raw", id)
		}
		if n := d.NVMe; n != nil {
			gauge(ch, descNVMePercentUsed, float64(n.PercentageUsed), dev)
			gauge(ch, descNVMeSpare, float64(n.AvailableSpare), dev)
			gauge(ch, descNVMeSpareThreshold, float64(n.AvailableSpareThreshold), dev)
			gauge(ch, descNVMeCritical, float64(n.CriticalWarning), dev)
			counter(ch, descNVMeMediaErrors, float64(n.MediaErrors), dev)
			counter(ch, descNVMeErrLog, float64(n.NumErrLogEntries), dev)
			counter(ch, descNVMeUnsafeShutdowns, float64(n.UnsafeShutdowns), dev)
			// data units are 1000 × 512 bytes; 0 = not reported
			if n.DataUnitsRead > 0 {
				counter(ch, descNVMeBytesRead, n.DataUnitsRead*512000, dev)
			}
			if n.DataUnitsWritten > 0 {
				counter(ch, descNVMeBytesWritten, n.DataUnitsWritten*512000, dev)
			}
		}
	}
}

func (c *Collector) collectZpool(ch chan<- prometheus.Metric, s *host.ZpoolSnapshot) {
	if s == nil {
		return
	}
	cap := newHardwareCap("zfs_pool", c.dropped)
	for _, p := range s.Pools {
		if code, ok := zfsHealthCodes[p.Health]; ok {
			gauge(ch, descPoolHealth, code, p.Name)
		}
		gauge(ch, descPoolSize, float64(p.SizeBytes), p.Name)
		gauge(ch, descPoolAllocated, float64(p.AllocatedBytes), p.Name)
		gauge(ch, descPoolFree, float64(p.FreeBytes), p.Name)
		gauge(ch, descPoolFreeing, float64(p.FreeingBytes), p.Name)
		gauge(ch, descPoolLeaked, float64(p.LeakedBytes), p.Name)
		// percent → ratio
		if p.FragmentationPct >= 0 {
			gauge(ch, descPoolFrag, p.FragmentationPct/100, p.Name)
		}
		gauge(ch, descPoolCapacity, p.CapacityPct/100, p.Name)
		gauge(ch, descPoolDedup, p.DedupRatio, p.Name)
		gauge(ch, descPoolReadonly, boolFloat(p.ReadOnly), p.Name)

		if !p.StatusOK {
			continue
		}
		gauge(ch, descPoolDataErrors, float64(p.DataErrors), p.Name)
		if fn := p.Scan.Function; fn != "" {
			gauge(ch, descPoolScanActive, boolFloat(p.Scan.InProgress), p.Name, fn)
			if !p.Scan.InProgress {
				gauge(ch, descPoolScanErrors, float64(p.Scan.Errors), p.Name, fn)
				if !p.Scan.LastEnd.IsZero() {
					gauge(ch, descPoolScanEnd, float64(p.Scan.LastEnd.Unix()), p.Name, fn)
				}
			}
		}
		for _, v := range p.Vdevs {
			if !cap.allow() {
				return
			}
			if code, ok := zfsHealthCodes[strings.ToUpper(v.State)]; ok {
				gauge(ch, descVdevHealth, code, p.Name, v.Name)
			}
			if v.HasErrors {
				gauge(ch, descVdevErrors, float64(v.Read), p.Name, v.Name, "read")
				gauge(ch, descVdevErrors, float64(v.Write), p.Name, v.Name, "write")
				gauge(ch, descVdevErrors, float64(v.Checksum), p.Name, v.Name, "checksum")
			}
		}
	}
}

func boolFloat(b bool) float64 {
	if b {
		return 1
	}
	return 0
}
