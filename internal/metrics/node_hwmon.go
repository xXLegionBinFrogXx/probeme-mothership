package metrics

import (
	"github.com/prometheus/client_golang/prometheus"

	"github.com/xXLegionBinFrogXx/probeme-mothership/internal/host"
)

// Matches node_exporter hwmon, incl. temp*_crit_alarm as *_celsius × 0.001.
var (
	hwmonLabels = []string{"chip", "sensor"}

	descHwmonChipNames = prometheus.NewDesc(
		"node_hwmon_chip_names", "Annotation metric for human-readable chip names",
		[]string{"chip", "chip_name"}, nil)
	descHwmonSensorLabel = prometheus.NewDesc(
		"node_hwmon_sensor_label", "Label for given chip and sensor",
		[]string{"chip", "sensor", "label"}, nil)

	descHwmonTemp     = hwmonDesc("node_hwmon_temp_celsius", "Hardware monitor for temperature (input)")
	descHwmonTempMax  = hwmonDesc("node_hwmon_temp_max_celsius", "Hardware monitor for temperature (max)")
	descHwmonTempCrit = hwmonDesc("node_hwmon_temp_crit_celsius", "Hardware monitor for temperature (crit)")
	descHwmonTempAlrm = hwmonDesc("node_hwmon_temp_alarm", "Hardware sensor alarm status (temp)")
	descHwmonTempCrAl = hwmonDesc("node_hwmon_temp_crit_alarm_celsius", "Hardware monitor for temperature (crit_alarm)")
	descHwmonFan      = hwmonDesc("node_hwmon_fan_rpm", "Hardware monitor for fan revolutions per minute (input)")
	descHwmonFanMin   = hwmonDesc("node_hwmon_fan_min_rpm", "Hardware monitor for fan revolutions per minute (min)")
	descHwmonFanAlrm  = hwmonDesc("node_hwmon_fan_alarm", "Hardware sensor alarm status (fan)")
	descHwmonFanFault = hwmonDesc("node_hwmon_fan_fault", "Hardware sensor fault status (fan)")
	descHwmonIn       = hwmonDesc("node_hwmon_in_volts", "Hardware monitor for voltage (input)")
	descHwmonInMin    = hwmonDesc("node_hwmon_in_min_volts", "Hardware monitor for voltage (min)")
	descHwmonInMax    = hwmonDesc("node_hwmon_in_max_volts", "Hardware monitor for voltage (max)")
	descHwmonInAlrm   = hwmonDesc("node_hwmon_in_alarm", "Hardware sensor alarm status (in)")
	descHwmonPower    = hwmonDesc("node_hwmon_power_watt", "Hardware monitor for power usage in watts (input)")
	descHwmonPowerAvg = hwmonDesc("node_hwmon_power_average_watt", "Hardware monitor for power usage in watts (average)")
)

func hwmonDesc(name, help string) *prometheus.Desc {
	return prometheus.NewDesc(name, help, hwmonLabels, nil)
}

type hwmonSeries struct {
	desc  *prometheus.Desc
	scale float64
}

var hwmonTable = map[string]map[string]hwmonSeries{
	"temp": {
		"input":      {descHwmonTemp, 1e-3},
		"max":        {descHwmonTempMax, 1e-3},
		"crit":       {descHwmonTempCrit, 1e-3},
		"alarm":      {descHwmonTempAlrm, 1},
		"crit_alarm": {descHwmonTempCrAl, 1e-3},
	},
	"fan": {
		"input": {descHwmonFan, 1},
		"min":   {descHwmonFanMin, 1},
		"alarm": {descHwmonFanAlrm, 1},
		"fault": {descHwmonFanFault, 1},
	},
	"in": {
		"input": {descHwmonIn, 1e-3},
		"min":   {descHwmonInMin, 1e-3},
		"max":   {descHwmonInMax, 1e-3},
		"alarm": {descHwmonInAlrm, 1},
	},
	"power": {
		"input":   {descHwmonPower, 1e-6},
		"average": {descHwmonPowerAvg, 1e-6},
	},
}

func (c *Collector) collectHwmon(ch chan<- prometheus.Metric, chips []host.HwmonChip) {
	cap := newHardwareCap("node_hwmon", c.dropped)
	for _, chip := range chips {
		if c.filters.HwmonChipExcluded(chip.Chip) {
			continue
		}
		if chip.Name != "" {
			gauge(ch, descHwmonChipNames, 1, chip.Chip, chip.Name)
		}
		for _, s := range chip.Sensors {
			if c.filters.HwmonSensorExcluded(chip.Chip, s.Sensor) {
				continue
			}
			if !cap.allow() {
				return
			}
			if s.Label != "" {
				gauge(ch, descHwmonSensorLabel, 1, chip.Chip, s.Sensor, s.Label)
			}
			for prop, v := range s.Values {
				if ser, ok := hwmonTable[s.Type][prop]; ok {
					gauge(ch, ser.desc, float64(v)*ser.scale, chip.Chip, s.Sensor)
				}
			}
		}
	}
}
