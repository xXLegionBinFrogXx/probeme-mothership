package config

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestLoadHostDefaults(t *testing.T) {
	cfg, _, err := Load(nil)
	require.NoError(t, err)
	require.Equal(t, Host{
		ProcPath: "/proc", SysPath: "/sys",
		CPUInfo: true, Hwmon: true, EDAC: true, ZFS: true,
		Smartctl: true, SmartctlPath: "smartctl", SmartctlInterval: time.Hour, SmartctlTimeout: time.Minute,
		Zpool: true, ZpoolPath: "zpool", ZpoolInterval: time.Minute, ZpoolTimeout: 30 * time.Second,
	}, cfg.Host)
}

func TestLoadHostDurations(t *testing.T) {
	cfg, _, err := Load([]string{"--collector.smartctl.interval=30m", "--collector.zpool.timeout=5s"})
	require.NoError(t, err)
	require.Equal(t, 30*time.Minute, cfg.Host.SmartctlInterval)
	require.Equal(t, 5*time.Second, cfg.Host.ZpoolTimeout)

	_, _, err = Load([]string{"--collector.zpool.interval=0s"})
	require.ErrorContains(t, err, "collector.zpool.interval must be > 0")
}

func TestLoadHwmonExcludes(t *testing.T) {
	cfg, _, err := Load(nil)
	require.NoError(t, err)
	require.Nil(t, cfg.Filters.HwmonSensorExclude, "empty flag excludes nothing")

	cfg, _, err = Load([]string{`--collector.hwmon.sensor-exclude=platform_nct6775_\d+;(in[0-9]+|temp[37])$`})
	require.NoError(t, err)
	require.True(t, cfg.Filters.HwmonSensorExclude.MatchString("platform_nct6775_2592;in10"))
	require.False(t, cfg.Filters.HwmonSensorExclude.MatchString("platform_nct6775_2592;temp1"))

	_, _, err = Load([]string{"--collector.hwmon.chip-exclude=("})
	require.ErrorContains(t, err, "collector.hwmon.chip-exclude")
}
