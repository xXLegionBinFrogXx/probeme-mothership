package host

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func tree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for p, content := range files {
		full := filepath.Join(root, p)
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o750))
		require.NoError(t, os.WriteFile(full, []byte(content), 0o600))
	}
}

func link(t *testing.T, target, name string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(name), 0o750))
	require.NoError(t, os.Symlink(target, name))
}

const x86CPUInfo = `processor	: 0
vendor_id	: AuthenticAMD
cpu family	: 25
model		: 17
model name	: AMD EPYC 9354 32-Core Processor
stepping	: 1
microcode	: 0xa101148
cache size	: 1024 KB
physical id	: 0
core id		: 0
flags		: fpu vme de pse

processor	: 1
vendor_id	: AuthenticAMD
cpu family	: 25
model		: 17
model name	: AMD EPYC 9354 32-Core Processor
stepping	: 1
microcode	: 0xa101148
cache size	: 1024 KB
physical id	: 0
core id		: 0
`

func TestReadCPUInfoX86(t *testing.T) {
	proc, sys := t.TempDir(), t.TempDir()
	tree(t, proc, map[string]string{"cpuinfo": x86CPUInfo})
	cpu := "devices/system/cpu/"
	tree(t, sys, map[string]string{
		cpu + "cpu0/topology/physical_package_id":            "0\n",
		cpu + "cpu0/topology/core_id":                        "0\n",
		cpu + "cpu0/cpufreq/scaling_cur_freq":                "3250000\n",
		cpu + "cpu0/cpufreq/cpuinfo_max_freq":                "3800000\n",
		cpu + "cpu0/thermal_throttle/core_throttle_count":    "7\n",
		cpu + "cpu0/thermal_throttle/package_throttle_count": "11\n",
		cpu + "cpu1/topology/physical_package_id":            "0\n",
		cpu + "cpu1/topology/core_id":                        "0\n",
		cpu + "cpu1/thermal_throttle/core_throttle_count":    "7\n",
		cpu + "cpu1/thermal_throttle/package_throttle_count": "11\n",
	})

	info, err := readCPUInfo(proc, sys)
	require.NoError(t, err)
	require.Len(t, info.CPUs, 2)
	c := info.CPUs[0]
	require.Equal(t, CPU{
		ID: "0", Package: "0", Core: "0", Vendor: "AuthenticAMD", Family: "25", Model: "17",
		ModelName: "AMD EPYC 9354 32-Core Processor", Microcode: "0xa101148", Stepping: "1",
		CacheSize: "1024 KB", Freq: CPUFreq{ScalingCurKHz: 3250000, MaxKHz: 3800000},
	}, c)
	require.Equal(t, CPUFreq{}, info.CPUs[1].Freq, "no cpufreq driver → zero")
	require.Equal(t, []Throttle{{Package: "0", Core: "0", Count: 7}}, info.CoreThrottles)
	require.Equal(t, []Throttle{{Package: "0", Count: 11}}, info.PackageThrottles)
}

func TestParseCPUInfoAArch64(t *testing.T) {
	cpus := parseCPUInfo(`processor	: 1
BogoMIPS	: 2000.00
CPU implementer	: 0x41
CPU architecture: 8
CPU variant	: 0x0
CPU part	: 0xd4f
CPU revision	: 1

processor	: 0
CPU implementer	: 0x41
CPU architecture: 8
CPU part	: 0xd4f
CPU revision	: 1

Hardware	: whatever
Serial		: 0000
`)
	require.Len(t, cpus, 2, "trailer block without processor is dropped")
	require.Equal(t, "0", cpus[0].ID, "sorted by processor number")
	require.Equal(t, "0x41", cpus[0].Vendor)
	require.Equal(t, "8", cpus[0].Family)
	require.Equal(t, "0xd4f", cpus[0].Model)
	require.Equal(t, "1", cpus[0].Stepping)
}

func TestReadHwmon(t *testing.T) {
	sys := t.TempDir()
	coretemp := filepath.Join(sys, "devices/platform/coretemp.0")
	nvme := filepath.Join(sys, "devices/pci0000:00/0000:00:01.1/0000:01:00.0/nvme/nvme0")
	tree(t, coretemp, map[string]string{
		"hwmon/hwmon3/name":             "coretemp\n",
		"hwmon/hwmon3/temp1_input":      "45000\n",
		"hwmon/hwmon3/temp1_label":      "Package id 0\n",
		"hwmon/hwmon3/temp1_crit":       "100000\n",
		"hwmon/hwmon3/temp1_crit_alarm": "0\n",
		"hwmon/hwmon3/temp1_type":       "1\n",
		"hwmon/hwmon3/temp2_input":      "43000\n",
		"hwmon/hwmon3/uevent":           "",
	})
	link(t, "../../../coretemp.0", filepath.Join(coretemp, "hwmon/hwmon3/device"))
	tree(t, nvme, map[string]string{
		"hwmon1/name":        "nvme\n",
		"hwmon1/temp1_input": "38850\n",
		"hwmon1/temp1_label": "Composite\n",
		"hwmon1/temp1_max":   "84850\n",
	})
	link(t, "..", filepath.Join(nvme, "hwmon1/device"))
	tree(t, sys, map[string]string{
		"class/hwmon/hwmon5/name":         "nct6775\n",
		"class/hwmon/hwmon5/fan1_input":   "1180\n",
		"class/hwmon/hwmon5/fan1_min":     "300\n",
		"class/hwmon/hwmon5/fan1_alarm":   "0\n",
		"class/hwmon/hwmon5/in0_input":    "1032\n",
		"class/hwmon/hwmon5/power1_input": "125500000\n",
	})
	link(t, filepath.Join(coretemp, "hwmon/hwmon3"), filepath.Join(sys, "class/hwmon/hwmon3"))
	link(t, filepath.Join(nvme, "hwmon1"), filepath.Join(sys, "class/hwmon/hwmon1"))

	chips, err := readHwmon(sys)
	require.NoError(t, err)
	require.Len(t, chips, 3)

	require.Equal(t, "nct6775", chips[0].Chip)
	require.Equal(t, []HwmonSensor{
		{Sensor: "fan1", Type: "fan", Values: map[string]int64{"input": 1180, "min": 300, "alarm": 0}},
		{Sensor: "in0", Type: "in", Values: map[string]int64{"input": 1032}},
		{Sensor: "power1", Type: "power", Values: map[string]int64{"input": 125500000}},
	}, chips[0].Sensors)

	require.Equal(t, "nvme_nvme0", chips[1].Chip)
	require.Equal(t, "nvme", chips[1].Name)
	require.Equal(t, []HwmonSensor{
		{Sensor: "temp1", Type: "temp", Label: "Composite", Values: map[string]int64{"input": 38850, "max": 84850}},
	}, chips[1].Sensors)

	require.Equal(t, "platform_coretemp_0", chips[2].Chip)
	require.Equal(t, "coretemp", chips[2].Name)
	require.Equal(t, []HwmonSensor{
		{Sensor: "temp1", Type: "temp", Label: "Package id 0", Values: map[string]int64{"input": 45000, "crit": 100000, "crit_alarm": 0}},
		{Sensor: "temp2", Type: "temp", Values: map[string]int64{"input": 43000}},
	}, chips[2].Sensors)
}

func TestReadHwmonDisambiguatesSharedDevice(t *testing.T) {
	sys := t.TempDir()
	dev := filepath.Join(sys, "devices/platform/vendor-wmi")
	for _, h := range []struct{ dir, name string }{{"hwmon2", "vendor"}, {"hwmon4", "vendor_wmi_sensors"}} {
		tree(t, dev, map[string]string{
			"hwmon/" + h.dir + "/name":        h.name + "\n",
			"hwmon/" + h.dir + "/temp1_input": "40000\n",
		})
		link(t, "../../../vendor-wmi", filepath.Join(dev, "hwmon", h.dir, "device"))
		link(t, filepath.Join(dev, "hwmon", h.dir), filepath.Join(sys, "class/hwmon", h.dir))
	}
	chips, err := readHwmon(sys)
	require.NoError(t, err)
	require.Len(t, chips, 2)
	require.Equal(t, "platform_vendor_wmi_vendor", chips[0].Chip)
	require.Equal(t, "platform_vendor_wmi_vendor_wmi_sensors", chips[1].Chip)
}

func TestReadEDAC(t *testing.T) {
	sys := t.TempDir()
	mc := "devices/system/edac/mc/"
	tree(t, sys, map[string]string{
		mc + "mc0/ce_count":        "3\n",
		mc + "mc0/ue_count":        "0\n",
		mc + "mc0/csrow0/ce_count": "3\n",
		mc + "mc0/csrow0/ue_count": "0\n",
		mc + "mc1/ce_count":        "0\n",
		mc + "mc1/ue_count":        "1\n",
	})
	mcs, err := readEDAC(sys)
	require.NoError(t, err)
	require.Equal(t, []EDACController{
		{Controller: "0", CE: 3, CSRows: []EDACCSRow{{CSRow: "0", CE: 3}}},
		{Controller: "1", UE: 1},
	}, mcs)
}

func TestReadZFS(t *testing.T) {
	proc := t.TempDir()
	tree(t, proc, map[string]string{
		"spl/kstat/zfs/arcstats": `13 1 0x01 123 33456 4296591236 1234567890
name                            type data
hits                            4    1000
misses                          4    10
size                            4    8589934592
c_max                           4    16777216000
arc_meta_used                   3    -1
`,
		"spl/kstat/zfs/pool1/state":  "ONLINE\n",
		"spl/kstat/zfs/backup/state": "DEGRADED\n",
	})
	z, err := readZFS(proc)
	require.NoError(t, err)
	require.Equal(t, map[string]uint64{"hits": 1000, "misses": 10, "size": 8589934592, "c_max": 16777216000}, z.ARC)
	require.Equal(t, []ZFSPoolState{{Pool: "backup", State: "degraded"}, {Pool: "pool1", State: "online"}}, z.Pools)
}

func TestReaderCollectSkipsMissingSources(t *testing.T) {
	r := &Reader{ProcPath: t.TempDir(), SysPath: t.TempDir(), CPU: true, Hwmon: true, EDAC: true, ZFS: true}
	s, err := r.Collect()
	require.NoError(t, err, "absent cpuinfo/hwmon/edac/zfs is normal")
	require.Nil(t, s.CPU)
	require.Empty(t, s.Hwmon)
	require.Empty(t, s.EDAC)
	require.Nil(t, s.ZFS)
}

func TestParseZpoolList(t *testing.T) {
	pools, err := parseZpoolList([]byte(
		"pool1\t7999999426560\t3200000000000\t4799999426560\t0\t0\t12\t40\t1.00\tONLINE\toff\n" +
			"backup\t1000\t900\t100\t5\t0\t-\t90\t1.50x\tDEGRADED\ton\n"))
	require.NoError(t, err)
	require.Equal(t, []ZPool{
		{Name: "pool1", Health: "ONLINE", SizeBytes: 7999999426560, AllocatedBytes: 3200000000000, FreeBytes: 4799999426560,
			FragmentationPct: 12, CapacityPct: 40, DedupRatio: 1},
		{Name: "backup", Health: "DEGRADED", SizeBytes: 1000, AllocatedBytes: 900, FreeBytes: 100, FreeingBytes: 5,
			FragmentationPct: -1, CapacityPct: 90, DedupRatio: 1.5, ReadOnly: true},
	}, pools)

	_, err = parseZpoolList([]byte("pool1\t1\t2\n"))
	require.Error(t, err)
}

const zpoolStatusOut = `  pool: backup
 state: DEGRADED
status: One or more devices are faulted in response to persistent errors.
	Sufficient replicas exist for the pool to continue functioning in a
	degraded state.
action: Replace the faulted device, or use 'zpool clear' to mark the device
	repaired.
  scan: resilver in progress since Tue Dec  1 10:00:00 2026
	1.23T scanned at 1.2G/s, 400G issued at 400M/s, 2.00T total
	0B resilvered, 20.00% done, 01:10:00 to go
config:

	NAME          STATE     READ WRITE CKSUM
	backup        DEGRADED     0     0     0
	  mirror-0    DEGRADED     0     0     0
	    spare-0   DEGRADED     0     0     0
	      sdb     FAULTED     12     3   104  too many errors
	      sdd     ONLINE       0     0     0
	    sdc       ONLINE       0     0     0
	spares
	  sdd         INUSE     currently in use

errors: 2 data errors, use '-v' for a list

  pool: pool1
 state: ONLINE
  scan: scrub repaired 0B in 00:42:17 with 0 errors on Sun Nov 29 00:42:18 2026
config:

	NAME                                   STATE     READ WRITE CKSUM
	pool1                                   ONLINE       0     0     0
	  raidz2-0                             ONLINE       0     0     0
	    /dev/disk/by-path/pci-0000:00:1f.2 ONLINE       0     0     0
	logs
	  nvme0n1p1                            ONLINE       0     0     0
	cache
	  nvme0n1p2                            ONLINE       0     0     0

errors: No known data errors
`

func TestParseZpoolStatus(t *testing.T) {
	st := parseZpoolStatus([]byte(zpoolStatusOut), time.UTC)
	require.Len(t, st, 2)

	b := st["backup"]
	require.Equal(t, ZScan{Function: "resilver", InProgress: true}, b.Scan)
	require.Equal(t, uint64(2), b.DataErrors)
	require.Equal(t, []ZVdev{
		{Name: "backup", State: "DEGRADED", HasErrors: true},
		{Name: "mirror-0", State: "DEGRADED", HasErrors: true},
		{Name: "spare-0", State: "DEGRADED", HasErrors: true},
		{Name: "sdb", State: "FAULTED", HasErrors: true, Read: 12, Write: 3, Checksum: 104},
		{Name: "sdd", State: "ONLINE", HasErrors: true},
		{Name: "sdc", State: "ONLINE", HasErrors: true},
	}, b.Vdevs, "INUSE spare row is a duplicate of sdd and is dropped")

	tk := st["pool1"]
	require.Equal(t, ZScan{Function: "scrub", LastEnd: time.Date(2026, 11, 29, 0, 42, 18, 0, time.UTC)}, tk.Scan)
	require.Zero(t, tk.DataErrors)
	names := make([]string, 0, len(tk.Vdevs))
	for _, v := range tk.Vdevs {
		names = append(names, v.Name)
	}
	require.Equal(t, []string{"pool1", "raidz2-0", "/dev/disk/by-path/pci-0000:00:1f.2", "nvme0n1p1", "nvme0n1p2"}, names)
}

func TestParseZpoolStatusFixture(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "zpool-status-raidz2-mirror.txt"))
	require.NoError(t, err)
	st := parseZpoolStatus(raw, time.UTC)
	require.Len(t, st, 2)

	require.Equal(t, ZScan{Function: "scrub", LastEnd: time.Date(2024, 1, 7, 3, 15, 0, 0, time.UTC)}, st["fast"].Scan)
	require.Len(t, st["fast"].Vdevs, 4)

	bulk := st["bulk"]
	require.Equal(t, ZScan{Function: "scrub", LastEnd: time.Date(2024, 1, 9, 14, 20, 30, 0, time.UTC)}, bulk.Scan,
		`"in 2 days 03:04:05" must parse`)
	require.Len(t, bulk.Vdevs, 8, "pool root + raidz2-0 + 6 disks")
	require.Equal(t, ZVdev{Name: "ata-HDD-MODEL_SERIAL03", State: "ONLINE", HasErrors: true}, bulk.Vdevs[2])
	require.Zero(t, bulk.DataErrors)
}

func TestZpoolCollect(t *testing.T) {
	var calls []string
	z := &Zpool{Path: "zpool", Timeout: time.Second, Run: func(_ context.Context, _ string, args ...string) ([]byte, int, error) {
		calls = append(calls, strings.Join(args, " "))
		switch args[0] {
		case "list":
			return []byte("pool1\t100\t40\t60\t0\t0\t3\t40\t1.00\tONLINE\toff\n"), 0, nil
		default:
			return []byte(zpoolStatusOut), 0, nil
		}
	}}
	snap, err := z.Collect(context.Background())
	require.NoError(t, err)
	require.Equal(t, []string{"list -Hp -o " + zpoolListProps, "status -p"}, calls)
	require.Len(t, snap.Pools, 1)
	require.True(t, snap.Pools[0].StatusOK)
	require.Equal(t, "scrub", snap.Pools[0].Scan.Function)
}

func TestZpoolCollectNoPools(t *testing.T) {
	z := &Zpool{Path: "zpool", Timeout: time.Second, Run: func(_ context.Context, _ string, args ...string) ([]byte, int, error) {
		require.Equal(t, "list", args[0], "no status call without pools")
		return nil, 0, nil
	}}
	snap, err := z.Collect(context.Background())
	require.NoError(t, err)
	require.Empty(t, snap.Pools)
}

const (
	smartScan = `{"devices":[
		{"name":"/dev/sda","info_name":"/dev/sda [SAT]","type":"sat","protocol":"ATA"},
		{"name":"/dev/nvme0","info_name":"/dev/nvme0","type":"nvme","protocol":"NVMe"},
		{"name":"/dev/bus/0","info_name":"/dev/bus/0 [megaraid_disk_04]","type":"megaraid,4","protocol":"SCSI"}]}`
	smartSATA = `{
		"smartctl":{"exit_status":0},
		"device":{"name":"/dev/sda","type":"sat","protocol":"ATA"},
		"model_family":"Example Enterprise HDD","model_name":"EXAMPLE-HDD-16T","serial_number":"TESTSERIAL0",
		"firmware_version":"SN03","user_capacity":{"blocks":31251759104,"bytes":16000900661248},
		"rotation_rate":7200,"form_factor":{"ata_value":2,"name":"3.5 inches"},
		"smart_status":{"passed":true},
		"ata_smart_attributes":{"revision":10,"table":[
			{"id":5,"name":"Reallocated_Sector_Ct","value":100,"worst":100,"thresh":10,
			 "flags":{"value":51,"string":"PO--CK ","prefailure":true},"raw":{"value":8,"string":"8"}},
			{"id":197,"name":"Current_Pending_Sector","value":100,"worst":100,"thresh":0,
			 "flags":{"value":18,"string":"-O--C- ","prefailure":false},"raw":{"value":0,"string":"0"}}]},
		"power_on_time":{"hours":21000},"power_cycle_count":42,"temperature":{"current":36},
		"ata_smart_error_log":{"summary":{"revision":1,"count":0}}}`
	smartNVMe = `{
		"smartctl":{"exit_status":0},
		"device":{"name":"/dev/nvme0","type":"nvme","protocol":"NVMe"},
		"model_name":"SAMSUNG MZQL23T8HCLS-00A07","serial_number":"TESTSERIAL1","firmware_version":"GDC5602Q",
		"nvme_total_capacity":3840755982336,
		"smart_status":{"passed":true},
		"nvme_smart_health_information_log":{"critical_warning":0,"temperature":41,"available_spare":100,
			"available_spare_threshold":10,"percentage_used":3,"data_units_read":1000,"data_units_written":2000,
			"power_cycles":12,"power_on_hours":9000,"unsafe_shutdowns":4,"media_errors":0,"num_err_log_entries":17},
		"power_on_time":{"hours":9000},"power_cycle_count":12,"temperature":{"current":41}}`
	smartStandby = `{"smartctl":{"exit_status":2,"messages":[{"string":"Device is in STANDBY mode, exit(2)","severity":"information"}]},
		"device":{"name":"/dev/sda","type":"sat","protocol":"ATA"}}`
)

func TestSmartCollect(t *testing.T) {
	sataOut, sataCode := smartSATA, 0
	nvmeOut := smartNVMe
	s := &Smartctl{Path: "smartctl", Timeout: time.Second, Run: func(_ context.Context, _ string, args ...string) ([]byte, int, error) {
		switch dev := args[len(args)-1]; {
		case dev == "--scan-open":
			return []byte(smartScan), 0, nil
		case dev == "/dev/sda":
			require.Contains(t, args, "--device=sat")
			require.Contains(t, args, "--nocheck=standby")
			return []byte(sataOut), sataCode, nil
		case dev == "/dev/nvme0":
			return []byte(nvmeOut), 0, nil
		default:
			return []byte("not json"), 0, nil
		}
	}}

	snap, err := s.Collect(context.Background(), nil)
	require.NoError(t, err, "a device that never returned SMART data (virtual media, card reader) doesn't fail the poll")
	require.Len(t, snap.Devices, 3)

	sda := snap.Devices[0]
	require.Equal(t, "sda", sda.Device)
	require.True(t, sda.Read)
	require.Equal(t, "Example Enterprise HDD", sda.ModelFamily)
	require.Equal(t, int64(7200), *sda.RotationRate)
	require.True(t, *sda.SmartPassed)
	require.Equal(t, uint64(21000), *sda.PowerOnHours)
	require.Equal(t, int64(36), *sda.TemperatureC)
	require.Equal(t, uint64(0), *sda.ErrorLogCount)
	require.Equal(t, SmartAttribute{ID: 5, Name: "Reallocated_Sector_Ct", FlagsShort: "PO--CK", Prefailure: true,
		Value: 100, Worst: 100, Thresh: 10, Raw: 8}, sda.Attributes[0])

	nv := snap.Devices[1]
	require.Equal(t, "nvme0", nv.Device)
	require.Nil(t, nv.RotationRate)
	require.Equal(t, uint64(3840755982336), nv.CapacityBytes)
	require.Equal(t, &NVMeHealth{AvailableSpare: 100, AvailableSpareThreshold: 10, PercentageUsed: 3,
		NumErrLogEntries: 17, UnsafeShutdowns: 4, DataUnitsRead: 1000, DataUnitsWritten: 2000}, nv.NVMe)

	mr := snap.Devices[2]
	require.Equal(t, "bus_0_megaraid_4", mr.Device)
	require.False(t, mr.Read)

	sataOut, sataCode = smartStandby, 2
	snap2, err := s.Collect(context.Background(), snap)
	require.NoError(t, err)
	sda2 := snap2.Devices[0]
	require.Equal(t, 2, sda2.ExitStatus)
	require.True(t, sda2.Read)
	require.Equal(t, uint64(21000), *sda2.PowerOnHours)

	nvmeOut = "garbage"
	snap3, err := s.Collect(context.Background(), snap2)
	require.ErrorContains(t, err, "/dev/nvme0")
	require.NotContains(t, err.Error(), "/dev/bus/0")
	require.True(t, snap3.Devices[1].Read)
	require.Equal(t, uint64(3), snap3.Devices[1].NVMe.PercentageUsed)
}

func TestParseSmartDeviceRealCaptures(t *testing.T) {
	read := func(name string) SmartDevice {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join("testdata", name))
		require.NoError(t, err)
		d, err := parseSmartDevice(raw)
		require.NoError(t, err)
		return d
	}

	nv := read("nvme-null-CT250P2SSD8-nvme0.json")
	require.Equal(t, "nvme", nv.Interface)
	require.Equal(t, "NVMe", nv.Protocol)
	require.Equal(t, "CT250P2SSD8", nv.ModelName)
	require.Equal(t, uint64(250059350016), nv.CapacityBytes)
	require.Nil(t, nv.RotationRate)
	require.True(t, *nv.SmartPassed)
	require.Equal(t, int64(26), *nv.TemperatureC)
	require.Equal(t, uint64(10147), *nv.PowerOnHours)
	require.Equal(t, uint64(8), *nv.PowerCycles)
	require.Equal(t, &NVMeHealth{AvailableSpare: 100, AvailableSpareThreshold: 5, NumErrLogEntries: 1,
		UnsafeShutdowns: 5, DataUnitsRead: 4932757, DataUnitsWritten: 1002900}, nv.NVMe)
	require.Empty(t, nv.Attributes)

	sata := read("WDC_WD20EFRX-68EUZN0_17.json")
	require.Equal(t, "sat", sata.Interface)
	require.Equal(t, "Western Digital Red", sata.ModelFamily)
	require.Equal(t, int64(5400), *sata.RotationRate)
	require.Equal(t, uint64(47657), *sata.PowerOnHours)
	require.Equal(t, uint64(0), *sata.ErrorLogCount)
	require.Nil(t, sata.NVMe)
	require.Len(t, sata.Attributes, 17)
	i := slices.IndexFunc(sata.Attributes, func(a SmartAttribute) bool { return a.ID == 5 })
	require.GreaterOrEqual(t, i, 0)
	require.Equal(t, SmartAttribute{ID: 5, Name: "Reallocated_Sector_Ct", FlagsShort: "PO--CK", Prefailure: true,
		Value: 200, Worst: 200, Thresh: 140}, sata.Attributes[i])

	sas := read("SEAGATE_ST373453LC_27.json")
	require.Equal(t, "scsi", sas.Interface)
	require.Equal(t, "SEAGATE ST373453LC", sas.ModelName, "scsi_model_name fallback")
	require.Equal(t, int64(15015), *sas.RotationRate)
	require.Equal(t, int64(34), *sas.TemperatureC)
	require.Equal(t, uint64(0), *sas.SCSIGrownDefects)
	require.True(t, *sas.SmartPassed)
}

func TestSmartCollectReportsPermissionDenied(t *testing.T) {
	s := &Smartctl{Path: "smartctl", Timeout: time.Second, Run: func(_ context.Context, _ string, args ...string) ([]byte, int, error) {
		if args[len(args)-1] == "--scan-open" {
			return []byte(`{"devices":[{"name":"/dev/sda","type":"sat"}]}`), 0, nil
		}
		return []byte(`{"smartctl":{"exit_status":2,"messages":[
			{"string":"Smartctl open device: /dev/sda [SAT] failed: Permission denied","severity":"error"}]}}`), 2, nil
	}}
	snap, err := s.Collect(context.Background(), nil)
	require.ErrorContains(t, err, "Permission denied")
	require.Equal(t, []SmartDevice{{Device: "sda", Name: "/dev/sda", Type: "sat", ExitStatus: 2}}, snap.Devices)
}

func TestSmartCollectScanFailure(t *testing.T) {
	s := &Smartctl{Path: "smartctl", Timeout: time.Second, Run: func(context.Context, string, ...string) ([]byte, int, error) {
		return []byte("permission denied"), 1, nil
	}}
	snap, err := s.Collect(context.Background(), nil)
	require.Error(t, err)
	require.Nil(t, snap)
}

func TestExecRunnerExitCode(t *testing.T) {
	out, code, err := ExecRunner(context.Background(), "sh", "-c", "echo $LC_ALL; exit 3")
	require.NoError(t, err, "non-zero exit is data, not an error")
	require.Equal(t, 3, code)
	require.Equal(t, "C\n", string(out))

	_, _, err = ExecRunner(context.Background(), filepath.Join(t.TempDir(), "missing"))
	require.Error(t, err)
}
