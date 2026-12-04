package metrics

import (
	"regexp"
	"strings"
)

// Filters: prefix excludes, plus hwmon regexes (HwmonSensor matches "chip;sensor").
type Filters struct {
	MountPoints []string
	FSTypes     []string
	NetDevices  []string
	DiskDevices []string

	HwmonChip   *regexp.Regexp
	HwmonSensor *regexp.Regexp
}

func NewFilters(mountPoints, fsTypes, netDevices, diskDevices []string, hwmonChip, hwmonSensor *regexp.Regexp) Filters {
	return Filters{
		MountPoints: mountPoints,
		FSTypes:     fsTypes,
		NetDevices:  netDevices,
		DiskDevices: diskDevices,
		HwmonChip:   hwmonChip,
		HwmonSensor: hwmonSensor,
	}
}

func excluded(prefixes []string, v string) bool {
	for _, p := range prefixes {
		if p != "" && strings.HasPrefix(v, p) {
			return true
		}
	}
	return false
}

func (f Filters) MountExcluded(mountpoint string) bool { return excluded(f.MountPoints, mountpoint) }
func (f Filters) FSTypeExcluded(fs string) bool        { return excluded(f.FSTypes, fs) }
func (f Filters) NetDeviceExcluded(dev string) bool    { return excluded(f.NetDevices, dev) }
func (f Filters) DiskExcluded(dev string) bool         { return excluded(f.DiskDevices, dev) }

func (f Filters) HwmonChipExcluded(chip string) bool {
	return f.HwmonChip != nil && f.HwmonChip.MatchString(chip)
}

func (f Filters) HwmonSensorExcluded(chip, sensor string) bool {
	return f.HwmonSensor != nil && f.HwmonSensor.MatchString(chip+";"+sensor)
}
