package metrics

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/stretchr/testify/require"

	"github.com/xXLegionBinFrogXx/probeme-mothership/internal/host"
)

func ptr[T any](v T) *T { return &v }

func hostFixture() *host.Snapshot {
	return &host.Snapshot{
		CPU: &host.CPUInfo{
			CPUs: []host.CPU{{
				ID: "0", Package: "0", Core: "0", Vendor: "GenuineIntel", Family: "6", Model: "143",
				ModelName: "Intel(R) Xeon(R) Gold 6430", Microcode: "0x2b0004d0", Stepping: "8", CacheSize: "61440 KB",
				Freq: host.CPUFreq{ScalingCurKHz: 2100000, MaxKHz: 3400000},
			}},
			CoreThrottles:    []host.Throttle{{Package: "0", Core: "0", Count: 3}},
			PackageThrottles: []host.Throttle{{Package: "0", Count: 5}},
		},
		Hwmon: []host.HwmonChip{{
			Chip: "platform_coretemp_0", Name: "coretemp",
			Sensors: []host.HwmonSensor{
				{Sensor: "temp1", Type: "temp", Label: "Package id 0", Values: map[string]int64{"input": 71000, "crit": 100000, "crit_alarm": 1}},
				{Sensor: "fan1", Type: "fan", Values: map[string]int64{"input": 0, "alarm": 1}},
				{Sensor: "in0", Type: "in", Values: map[string]int64{"input": 1200}},
				{Sensor: "power1", Type: "power", Values: map[string]int64{"average": 250000000}},
			},
		}},
		EDAC: []host.EDACController{{Controller: "0", CE: 12, UE: 0, CSRows: []host.EDACCSRow{{CSRow: "2", CE: 12}}}},
		ZFS: &host.ZFSStats{
			ARC:   map[string]uint64{"hits": 900, "misses": 100, "size": 4096, "not_exported": 1},
			Pools: []host.ZFSPoolState{{Pool: "pool1", State: "degraded"}},
		},
	}
}

func TestCollectHostFamilies(t *testing.T) {
	c, _ := testCollector(t, nil, Filters{})
	c.pub.StoreHost(hostFixture())
	expected := `
# HELP node_cpu_info CPU information from /proc/cpuinfo.
# TYPE node_cpu_info gauge
node_cpu_info{cachesize="61440 KB",core="0",cpu="0",family="6",microcode="0x2b0004d0",model="143",model_name="Intel(R) Xeon(R) Gold 6430",package="0",stepping="8",vendor="GenuineIntel"} 1
# HELP node_cpu_scaling_frequency_hertz Current scaled CPU thread frequency in hertz.
# TYPE node_cpu_scaling_frequency_hertz gauge
node_cpu_scaling_frequency_hertz{cpu="0"} 2.1e+09
# HELP node_cpu_frequency_max_hertz Maximum CPU thread frequency in hertz.
# TYPE node_cpu_frequency_max_hertz gauge
node_cpu_frequency_max_hertz{cpu="0"} 3.4e+09
# HELP node_cpu_core_throttles_total Number of times this CPU core has been throttled.
# TYPE node_cpu_core_throttles_total counter
node_cpu_core_throttles_total{core="0",package="0"} 3
# HELP node_cpu_package_throttles_total Number of times this CPU package has been throttled.
# TYPE node_cpu_package_throttles_total counter
node_cpu_package_throttles_total{package="0"} 5
# HELP node_hwmon_chip_names Annotation metric for human-readable chip names
# TYPE node_hwmon_chip_names gauge
node_hwmon_chip_names{chip="platform_coretemp_0",chip_name="coretemp"} 1
# HELP node_hwmon_sensor_label Label for given chip and sensor
# TYPE node_hwmon_sensor_label gauge
node_hwmon_sensor_label{chip="platform_coretemp_0",label="Package id 0",sensor="temp1"} 1
# HELP node_hwmon_temp_celsius Hardware monitor for temperature (input)
# TYPE node_hwmon_temp_celsius gauge
node_hwmon_temp_celsius{chip="platform_coretemp_0",sensor="temp1"} 71
# HELP node_hwmon_temp_crit_celsius Hardware monitor for temperature (crit)
# TYPE node_hwmon_temp_crit_celsius gauge
node_hwmon_temp_crit_celsius{chip="platform_coretemp_0",sensor="temp1"} 100
# HELP node_hwmon_temp_crit_alarm_celsius Hardware monitor for temperature (crit_alarm)
# TYPE node_hwmon_temp_crit_alarm_celsius gauge
node_hwmon_temp_crit_alarm_celsius{chip="platform_coretemp_0",sensor="temp1"} 0.001
# HELP node_hwmon_fan_rpm Hardware monitor for fan revolutions per minute (input)
# TYPE node_hwmon_fan_rpm gauge
node_hwmon_fan_rpm{chip="platform_coretemp_0",sensor="fan1"} 0
# HELP node_hwmon_fan_alarm Hardware sensor alarm status (fan)
# TYPE node_hwmon_fan_alarm gauge
node_hwmon_fan_alarm{chip="platform_coretemp_0",sensor="fan1"} 1
# HELP node_hwmon_in_volts Hardware monitor for voltage (input)
# TYPE node_hwmon_in_volts gauge
node_hwmon_in_volts{chip="platform_coretemp_0",sensor="in0"} 1.2
# HELP node_hwmon_power_average_watt Hardware monitor for power usage in watts (average)
# TYPE node_hwmon_power_average_watt gauge
node_hwmon_power_average_watt{chip="platform_coretemp_0",sensor="power1"} 250
# HELP node_edac_correctable_errors_total Total correctable memory errors.
# TYPE node_edac_correctable_errors_total counter
node_edac_correctable_errors_total{controller="0"} 12
# HELP node_edac_csrow_correctable_errors_total Total correctable memory errors for this csrow.
# TYPE node_edac_csrow_correctable_errors_total counter
node_edac_csrow_correctable_errors_total{controller="0",csrow="2"} 12
# HELP node_zfs_arc_hits kstat.zfs.misc.arcstats.hits
# TYPE node_zfs_arc_hits untyped
node_zfs_arc_hits 900
# HELP node_zfs_arc_size kstat.zfs.misc.arcstats.size
# TYPE node_zfs_arc_size untyped
node_zfs_arc_size 4096
# HELP node_zfs_zpool_state kstat.zfs.misc.state
# TYPE node_zfs_zpool_state gauge
node_zfs_zpool_state{state="degraded",zpool="pool1"} 1
node_zfs_zpool_state{state="faulted",zpool="pool1"} 0
node_zfs_zpool_state{state="offline",zpool="pool1"} 0
node_zfs_zpool_state{state="online",zpool="pool1"} 0
node_zfs_zpool_state{state="removed",zpool="pool1"} 0
node_zfs_zpool_state{state="suspended",zpool="pool1"} 0
node_zfs_zpool_state{state="unavail",zpool="pool1"} 0
`
	require.NoError(t, testutil.CollectAndCompare(c, strings.NewReader(expected),
		"node_cpu_info", "node_cpu_scaling_frequency_hertz", "node_cpu_frequency_max_hertz",
		"node_cpu_core_throttles_total", "node_cpu_package_throttles_total",
		"node_hwmon_chip_names", "node_hwmon_sensor_label", "node_hwmon_temp_celsius",
		"node_hwmon_temp_crit_celsius", "node_hwmon_temp_crit_alarm_celsius", "node_hwmon_fan_rpm",
		"node_hwmon_fan_alarm", "node_hwmon_in_volts", "node_hwmon_power_average_watt",
		"node_edac_correctable_errors_total", "node_edac_csrow_correctable_errors_total",
		"node_zfs_arc_hits", "node_zfs_arc_size", "node_zfs_zpool_state"))
}

func smartFixture() *host.SmartSnapshot {
	return &host.SmartSnapshot{Devices: []host.SmartDevice{
		{
			Device: "sda", Name: "/dev/sda", Type: "sat", ExitStatus: 64, Read: true,
			Interface: "sat", Protocol: "ATA", ModelFamily: "Example Enterprise HDD", ModelName: "EXAMPLE-HDD-16T",
			Serial: "TESTSERIAL0", Firmware: "SN03", FormFactor: "3.5 inches", CapacityBytes: 16000900661248,
			RotationRate: ptr(int64(7200)), SmartPassed: ptr(true), TemperatureC: ptr(int64(36)),
			PowerOnHours: ptr(uint64(2)), PowerCycles: ptr(uint64(42)), ErrorLogCount: ptr(uint64(3)),
			Attributes: []host.SmartAttribute{{ID: 5, Name: "Reallocated_Sector_Ct", FlagsShort: "PO--CK", Value: 100, Worst: 99, Thresh: 10, Raw: 8}},
		},
		{
			Device: "nvme0", Name: "/dev/nvme0", Type: "nvme", Read: true, Interface: "nvme", Protocol: "NVMe",
			SmartPassed: ptr(false),
			NVMe: &host.NVMeHealth{CriticalWarning: 4, AvailableSpare: 9, AvailableSpareThreshold: 10,
				PercentageUsed: 101, MediaErrors: 2, DataUnitsWritten: 2},
		},
		{Device: "sdb", Name: "/dev/sdb", Type: "sat", ExitStatus: 2},
	}}
}

func TestCollectSmart(t *testing.T) {
	c, _ := testCollector(t, nil, Filters{})
	c.pub.StoreSmart(smartFixture())
	expected := `
# HELP smartctl_device Device info
# TYPE smartctl_device gauge
smartctl_device{device="nvme0",firmware_version="",form_factor="",interface="nvme",model_family="",model_name="",protocol="NVMe",serial_number=""} 1
smartctl_device{device="sda",firmware_version="SN03",form_factor="3.5 inches",interface="sat",model_family="Example Enterprise HDD",model_name="EXAMPLE-HDD-16T",protocol="ATA",serial_number="TESTSERIAL0"} 1
# HELP smartctl_device_smartctl_exit_status Exit status of smartctl on device (bit 3: failing, 4: prefail attribute at threshold, 6: error log, 7: self-test errors)
# TYPE smartctl_device_smartctl_exit_status gauge
smartctl_device_smartctl_exit_status{device="nvme0"} 0
smartctl_device_smartctl_exit_status{device="sda"} 64
smartctl_device_smartctl_exit_status{device="sdb"} 2
# HELP smartctl_device_smart_status General smart status (1 passed, 0 failed)
# TYPE smartctl_device_smart_status gauge
smartctl_device_smart_status{device="nvme0"} 0
smartctl_device_smart_status{device="sda"} 1
# HELP smartctl_device_power_on_seconds Device power on seconds
# TYPE smartctl_device_power_on_seconds counter
smartctl_device_power_on_seconds{device="sda"} 7200
# HELP smartctl_device_attribute Device attributes
# TYPE smartctl_device_attribute gauge
smartctl_device_attribute{attribute_flags_short="PO--CK",attribute_id="5",attribute_name="Reallocated_Sector_Ct",attribute_value_type="raw",device="sda"} 8
smartctl_device_attribute{attribute_flags_short="PO--CK",attribute_id="5",attribute_name="Reallocated_Sector_Ct",attribute_value_type="thresh",device="sda"} 10
smartctl_device_attribute{attribute_flags_short="PO--CK",attribute_id="5",attribute_name="Reallocated_Sector_Ct",attribute_value_type="value",device="sda"} 100
smartctl_device_attribute{attribute_flags_short="PO--CK",attribute_id="5",attribute_name="Reallocated_Sector_Ct",attribute_value_type="worst",device="sda"} 99
# HELP smartctl_device_critical_warning NVMe critical warning bitmask (0 = none)
# TYPE smartctl_device_critical_warning gauge
smartctl_device_critical_warning{device="nvme0"} 4
# HELP smartctl_device_available_spare Normalized percentage (0 to 100%) of the remaining spare capacity available
# TYPE smartctl_device_available_spare gauge
smartctl_device_available_spare{device="nvme0"} 9
# HELP smartctl_device_bytes_written Bytes written as counted by the device
# TYPE smartctl_device_bytes_written counter
smartctl_device_bytes_written{device="nvme0"} 1.024e+06
`
	require.NoError(t, testutil.CollectAndCompare(c, strings.NewReader(expected),
		"smartctl_device", "smartctl_device_smartctl_exit_status", "smartctl_device_smart_status",
		"smartctl_device_power_on_seconds", "smartctl_device_attribute", "smartctl_device_critical_warning",
		"smartctl_device_available_spare", "smartctl_device_bytes_written"))
	require.Equal(t, 0, testutil.CollectAndCount(c, "smartctl_device_bytes_read"), "0 data units = not reported")
	require.Equal(t, 1, testutil.CollectAndCount(c, "smartctl_device_rotation_rate"), "HDD only")
}

func zpoolFixture() *host.ZpoolSnapshot {
	return &host.ZpoolSnapshot{Pools: []host.ZPool{
		{
			Name: "pool1", Health: "DEGRADED", SizeBytes: 1000, AllocatedBytes: 850, FreeBytes: 150,
			FragmentationPct: 31, CapacityPct: 85, DedupRatio: 1, StatusOK: true, DataErrors: 2,
			Scan: host.ZScan{Function: "scrub", Errors: 1, LastEnd: time.Unix(1764376938, 0)},
			Vdevs: []host.ZVdev{
				{Name: "pool1", State: "DEGRADED", HasErrors: true},
				{Name: "sdb", State: "FAULTED", HasErrors: true, Read: 12, Write: 3, Checksum: 104},
				{Name: "sdd", State: "INUSE"},
			},
		},
		{Name: "fresh", Health: "ONLINE", FragmentationPct: -1},
	}}
}

func TestCollectZpool(t *testing.T) {
	c, _ := testCollector(t, nil, Filters{})
	c.pub.StoreZpool(zpoolFixture())
	expected := `
# HELP zfs_pool_health Health status code for the pool [0: ONLINE, 1: DEGRADED, 2: FAULTED, 3: OFFLINE, 4: UNAVAIL, 5: REMOVED, 6: SUSPENDED].
# TYPE zfs_pool_health gauge
zfs_pool_health{pool="fresh"} 0
zfs_pool_health{pool="pool1"} 1
# HELP zfs_pool_capacity_ratio Ratio of pool space used.
# TYPE zfs_pool_capacity_ratio gauge
zfs_pool_capacity_ratio{pool="fresh"} 0
zfs_pool_capacity_ratio{pool="pool1"} 0.85
# HELP zfs_pool_fragmentation_ratio The fragmentation ratio of the pool.
# TYPE zfs_pool_fragmentation_ratio gauge
zfs_pool_fragmentation_ratio{pool="pool1"} 0.31
# HELP zfs_pool_vdev_health Health status code of a vdev (same codes as zfs_pool_health).
# TYPE zfs_pool_vdev_health gauge
zfs_pool_vdev_health{pool="pool1",vdev="sdb"} 2
zfs_pool_vdev_health{pool="pool1",vdev="pool1"} 1
# HELP zfs_pool_vdev_errors Vdev I/O error counters since the last zpool clear or import.
# TYPE zfs_pool_vdev_errors gauge
zfs_pool_vdev_errors{pool="pool1",type="checksum",vdev="sdb"} 104
zfs_pool_vdev_errors{pool="pool1",type="checksum",vdev="pool1"} 0
zfs_pool_vdev_errors{pool="pool1",type="read",vdev="sdb"} 12
zfs_pool_vdev_errors{pool="pool1",type="read",vdev="pool1"} 0
zfs_pool_vdev_errors{pool="pool1",type="write",vdev="sdb"} 3
zfs_pool_vdev_errors{pool="pool1",type="write",vdev="pool1"} 0
# HELP zfs_pool_data_errors Permanent data errors reported by zpool status.
# TYPE zfs_pool_data_errors gauge
zfs_pool_data_errors{pool="pool1"} 2
# HELP zfs_pool_scan_errors Errors found by the last completed scrub or resilver.
# TYPE zfs_pool_scan_errors gauge
zfs_pool_scan_errors{function="scrub",pool="pool1"} 1
# HELP zfs_pool_scan_end_timestamp_seconds Completion time of the last scrub or resilver.
# TYPE zfs_pool_scan_end_timestamp_seconds gauge
zfs_pool_scan_end_timestamp_seconds{function="scrub",pool="pool1"} 1.764376938e+09
`
	require.NoError(t, testutil.CollectAndCompare(c, strings.NewReader(expected),
		"zfs_pool_health", "zfs_pool_capacity_ratio", "zfs_pool_fragmentation_ratio",
		"zfs_pool_vdev_health", "zfs_pool_vdev_errors", "zfs_pool_data_errors",
		"zfs_pool_scan_errors", "zfs_pool_scan_end_timestamp_seconds"))
}

func TestCollectorPedanticWithAllSources(t *testing.T) {
	c, _ := testCollector(t, fixture(), Filters{})
	c.pub.StoreHost(hostFixture())
	c.pub.StoreSmart(smartFixture())
	c.pub.StoreZpool(zpoolFixture())
	reg := prometheus.NewPedanticRegistry()
	require.NoError(t, reg.Register(c))
	_, err := reg.Gather()
	require.NoError(t, err)
}

func TestCollectFilesystemDedupesRepeatedMounts(t *testing.T) {
	s := fixture()
	s.Filesystem.Mounts = append(s.Filesystem.Mounts, s.Filesystem.Mounts[0])
	c, _ := testCollector(t, s, Filters{})
	require.Equal(t, 2, testutil.CollectAndCount(c, "node_filesystem_size_bytes"))
}

func TestCollectHwmonExcludes(t *testing.T) {
	c, _ := testCollector(t, nil, Filters{
		HwmonSensor: regexp.MustCompile(`^platform_coretemp_0;(fan|in)[0-9]+$`),
	})
	c.pub.StoreHost(hostFixture())
	require.Equal(t, 0, testutil.CollectAndCount(c, "node_hwmon_fan_rpm"))
	require.Equal(t, 0, testutil.CollectAndCount(c, "node_hwmon_in_volts"))
	require.Equal(t, 1, testutil.CollectAndCount(c, "node_hwmon_temp_celsius"))

	c.filters.HwmonChip = regexp.MustCompile(`coretemp`)
	require.Equal(t, 0, testutil.CollectAndCount(c, "node_hwmon_temp_celsius"))
	require.Equal(t, 0, testutil.CollectAndCount(c, "node_hwmon_chip_names"))
}
