// Package config parses flags and PME_* environment variables.
package config

import (
	"flag"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Default filter lists, mirroring node_exporter.
const (
	DefaultMountPointsExclude = "/dev,/proc,/sys,/run,/var/lib/docker"
	DefaultFSTypesExclude     = "autofs,binfmt_misc,bpf,cgroup,cgroup2,configfs,debugfs,devpts," +
		"devtmpfs,fusectl,hugetlbfs,mqueue,nsfs,overlay,proc,procfs,pstore," +
		"rpc_pipefs,securityfs,selinuxfs,squashfs,sysfs,tracefs"
	DefaultNetDevicesExclude  = "lo,veth,docker,br-,virbr"
	DefaultDiskDevicesExclude = "loop,ram,dm-"
)

type Filters struct {
	MountPointsExclude []string
	FSTypesExclude     []string
	NetDevicesExclude  []string
	DiskDevicesExclude []string
	HwmonChipExclude   *regexp.Regexp
	HwmonSensorExclude *regexp.Regexp
}

type Host struct {
	ProcPath string
	SysPath  string

	CPUInfo bool
	Hwmon   bool
	EDAC    bool
	ZFS     bool

	Smartctl         bool
	SmartctlPath     string
	SmartctlInterval time.Duration
	SmartctlTimeout  time.Duration

	Zpool         bool
	ZpoolPath     string
	ZpoolInterval time.Duration
	ZpoolTimeout  time.Duration
}

type Config struct {
	Providers       []string
	ProviderDir     string
	ProbeInterval   time.Duration
	ProbeTimeout    time.Duration
	ListenAddress   string
	LogLevel        string
	RequireProvider bool
	Filters         Filters
	Host            Host
}

func Load(args []string) (*Config, bool, error) {
	fs := flag.NewFlagSet("probeme-mothership", flag.ContinueOnError)

	var (
		versionFlag     bool
		providers       string
		providerDir     string
		interval        = fs.String("probe.interval", envOr("PME_PROBE_INTERVAL", "5s"), "collect interval (env PME_PROBE_INTERVAL)")
		timeout         = fs.String("probe.timeout", envOr("PME_PROBE_TIMEOUT", "3s"), "collect timeout (env PME_PROBE_TIMEOUT)")
		listen          = fs.String("web.listen-address", envOr("PME_WEB_LISTEN_ADDRESS", "127.0.0.1:9167"), "listen address (env PME_WEB_LISTEN_ADDRESS)")
		logLevel        = fs.String("log.level", envOr("PME_LOG_LEVEL", "info"), "log level: debug, info, warn, error (env PME_LOG_LEVEL)")
		requireProvider bool
		mountExcludes   = fs.String("collector.filesystem.mountpoints-exclude", envOr("PME_FS_MOUNTPOINTS_EXCLUDE", DefaultMountPointsExclude), "prefix exclude list for mountpoints")
		fstypeExcludes  = fs.String("collector.filesystem.fstypes-exclude", envOr("PME_FS_TYPES_EXCLUDE", DefaultFSTypesExclude), "prefix exclude list for filesystem types")
		netdevExcludes  = fs.String("collector.netdev.devices-exclude", envOr("PME_NETDEV_DEVICES_EXCLUDE", DefaultNetDevicesExclude), "prefix exclude list for net devices")
		diskExcludes    = fs.String("collector.disk.devices-exclude", envOr("PME_DISK_DEVICES_EXCLUDE", DefaultDiskDevicesExclude), "prefix exclude list for disk devices")
		hwmonChipExcl   = fs.String("collector.hwmon.chip-exclude", envOr("PME_HWMON_CHIP_EXCLUDE", ""), "regexp of hwmon chip labels to exclude (env PME_HWMON_CHIP_EXCLUDE)")
		hwmonSensorExcl = fs.String("collector.hwmon.sensor-exclude", envOr("PME_HWMON_SENSOR_EXCLUDE", ""), `regexp matched against "chip;sensor" to exclude, e.g. "platform_nct6775_\d+;in[0-9]+" (env PME_HWMON_SENSOR_EXCLUDE)`)
	)

	fs.BoolVar(&versionFlag, "version", false, "print version and exit")
	fs.StringVar(&providers, "providers", envOr("PME_PROVIDERS", ""), "comma-separated provider .so paths; overrides provider.dir discovery")
	fs.StringVar(&providerDir, "provider.dir", envOr("PME_PROVIDER_DIR", "/usr/local/lib"), "directory globbed for libprobeme_*.so (env PME_PROVIDER_DIR)")
	fs.BoolVar(&requireProvider, "require-provider", envBool("PME_REQUIRE_PROVIDER", false), "exit 2 when no usable provider is found")

	var h Host
	fs.StringVar(&h.ProcPath, "path.procfs", envOr("PME_PATH_PROCFS", "/proc"), "procfs mount point for host collectors (env PME_PATH_PROCFS)")
	fs.StringVar(&h.SysPath, "path.sysfs", envOr("PME_PATH_SYSFS", "/sys"), "sysfs mount point for host collectors (env PME_PATH_SYSFS)")
	fs.BoolVar(&h.CPUInfo, "collector.cpu.info", envBool("PME_COLLECTOR_CPU_INFO", true), "export CPU identity, cpufreq and thermal throttle counters (env PME_COLLECTOR_CPU_INFO)")
	fs.BoolVar(&h.Hwmon, "collector.hwmon", envBool("PME_COLLECTOR_HWMON", true), "export hwmon temperatures, fans, voltages, power (env PME_COLLECTOR_HWMON)")
	fs.BoolVar(&h.EDAC, "collector.edac", envBool("PME_COLLECTOR_EDAC", true), "export EDAC memory error counters (env PME_COLLECTOR_EDAC)")
	fs.BoolVar(&h.ZFS, "collector.zfs", envBool("PME_COLLECTOR_ZFS", true), "export ZFS ARC and pool state kstats (env PME_COLLECTOR_ZFS)")
	fs.BoolVar(&h.Smartctl, "collector.smartctl", envBool("PME_COLLECTOR_SMARTCTL", true), "export SMART data via smartctl; skipped when smartctl is not installed (env PME_COLLECTOR_SMARTCTL)")
	fs.StringVar(&h.SmartctlPath, "collector.smartctl.path", envOr("PME_SMARTCTL_PATH", "smartctl"), "smartctl binary (env PME_SMARTCTL_PATH)")
	fs.BoolVar(&h.Zpool, "collector.zpool", envBool("PME_COLLECTOR_ZPOOL", true), "export zpool health, capacity, vdev errors and scrub results; skipped when zpool is not installed (env PME_COLLECTOR_ZPOOL)")
	fs.StringVar(&h.ZpoolPath, "collector.zpool.path", envOr("PME_ZPOOL_PATH", "zpool"), "zpool binary (env PME_ZPOOL_PATH)")
	durations := []struct {
		dst  *time.Duration
		flag string
		raw  *string
	}{
		{&h.SmartctlInterval, "collector.smartctl.interval", fs.String("collector.smartctl.interval", envOr("PME_SMARTCTL_INTERVAL", "1h"), "SMART poll interval; each read restarts drive idle timers (env PME_SMARTCTL_INTERVAL)")},
		{&h.SmartctlTimeout, "collector.smartctl.timeout", fs.String("collector.smartctl.timeout", envOr("PME_SMARTCTL_TIMEOUT", "1m"), "timeout per smartctl invocation (env PME_SMARTCTL_TIMEOUT)")},
		{&h.ZpoolInterval, "collector.zpool.interval", fs.String("collector.zpool.interval", envOr("PME_ZPOOL_INTERVAL", "1m"), "zpool poll interval (env PME_ZPOOL_INTERVAL)")},
		{&h.ZpoolTimeout, "collector.zpool.timeout", fs.String("collector.zpool.timeout", envOr("PME_ZPOOL_TIMEOUT", "30s"), "timeout per zpool invocation (env PME_ZPOOL_TIMEOUT)")},
	}

	if err := fs.Parse(args); err != nil {
		return nil, false, err
	}

	cfg := &Config{
		Providers:       splitList(providers),
		ProviderDir:     providerDir,
		ListenAddress:   *listen,
		LogLevel:        *logLevel,
		RequireProvider: requireProvider,
		Filters: Filters{
			MountPointsExclude: splitList(*mountExcludes),
			FSTypesExclude:     splitList(*fstypeExcludes),
			NetDevicesExclude:  splitList(*netdevExcludes),
			DiskDevicesExclude: splitList(*diskExcludes),
		},
	}

	var err error
	if cfg.Filters.HwmonChipExclude, err = optionalRegexp(*hwmonChipExcl); err != nil {
		return nil, false, fmt.Errorf("--collector.hwmon.chip-exclude: %w", err)
	}
	if cfg.Filters.HwmonSensorExclude, err = optionalRegexp(*hwmonSensorExcl); err != nil {
		return nil, false, fmt.Errorf("--collector.hwmon.sensor-exclude: %w", err)
	}
	if cfg.ProbeInterval, err = time.ParseDuration(*interval); err != nil {
		return nil, false, fmt.Errorf("--probe.interval: %w", err)
	}
	if cfg.ProbeTimeout, err = time.ParseDuration(*timeout); err != nil {
		return nil, false, fmt.Errorf("--probe.timeout: %w", err)
	}
	for _, d := range durations {
		if *d.dst, err = time.ParseDuration(*d.raw); err != nil {
			return nil, false, fmt.Errorf("--%s: %w", d.flag, err)
		}
		if *d.dst <= 0 {
			return nil, false, fmt.Errorf("--%s must be > 0, got %s", d.flag, *d.dst)
		}
	}
	cfg.Host = h

	if err := cfg.validate(); err != nil {
		return nil, false, err
	}
	return cfg, versionFlag, nil
}

func optionalRegexp(s string) (*regexp.Regexp, error) {
	if s == "" {
		return nil, nil
	}
	return regexp.Compile(s)
}

func (c *Config) validate() error {
	if c.ProbeInterval <= 0 {
		return fmt.Errorf("--probe.interval must be > 0, got %s", c.ProbeInterval)
	}
	if c.ProbeTimeout <= 0 {
		return fmt.Errorf("--probe.timeout must be > 0, got %s", c.ProbeTimeout)
	}
	switch c.LogLevel {
	case "debug", "info", "warn", "error":
	default:
		return fmt.Errorf("--log.level must be one of debug, info, warn, error; got %q", c.LogLevel)
	}
	if c.ProviderDir == "" && len(c.Providers) == 0 {
		return fmt.Errorf("no providers given and --provider.dir empty")
	}
	return nil
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envBool(key string, def bool) bool {
	if v := os.Getenv(key); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
	}
	return def
}

func splitList(s string) []string {
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
