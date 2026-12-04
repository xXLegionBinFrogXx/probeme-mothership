package host

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

type Smartctl struct {
	Path    string
	Timeout time.Duration
	Run     Runner
}

type SmartSnapshot struct {
	Devices []SmartDevice
}

type SmartDevice struct {
	Device     string
	Name       string
	Type       string
	ExitStatus int
	Read       bool

	Interface        string
	Protocol         string
	ModelFamily      string
	ModelName        string
	Serial           string
	Firmware         string
	FormFactor       string
	CapacityBytes    uint64
	RotationRate     *int64
	SmartPassed      *bool
	TemperatureC     *int64
	PowerOnHours     *uint64
	PowerCycles      *uint64
	ErrorLogCount    *uint64
	SCSIGrownDefects *uint64
	NVMe             *NVMeHealth
	Attributes       []SmartAttribute
}

type NVMeHealth struct {
	CriticalWarning         uint64  `json:"critical_warning"`
	AvailableSpare          uint64  `json:"available_spare"`
	AvailableSpareThreshold uint64  `json:"available_spare_threshold"`
	PercentageUsed          uint64  `json:"percentage_used"`
	MediaErrors             uint64  `json:"media_errors"`
	NumErrLogEntries        uint64  `json:"num_err_log_entries"`
	UnsafeShutdowns         uint64  `json:"unsafe_shutdowns"`
	DataUnitsRead           float64 `json:"data_units_read"`
	DataUnitsWritten        float64 `json:"data_units_written"`
}

type SmartAttribute struct {
	ID         int
	Name       string
	FlagsShort string
	Prefailure bool
	Value      int
	Worst      int
	Thresh     int
	Raw        int64
}

const (
	smartExitCmdLine = 1 << 0
	smartExitOpen    = 1 << 1
)

// Collect errors only on drives that read before, or when none is readable.
func (s *Smartctl) Collect(ctx context.Context, prev *SmartSnapshot) (*SmartSnapshot, error) {
	scanCtx, cancel := context.WithTimeout(ctx, s.Timeout)
	out, _, err := s.Run(scanCtx, s.Path, "--json", "--scan-open")
	cancel()
	if err != nil {
		return nil, fmt.Errorf("smartctl --scan-open: %w", err)
	}
	devs, err := parseSmartScan(out)
	if err != nil {
		return nil, err
	}

	old := map[string]*SmartDevice{}
	if prev != nil {
		for i := range prev.Devices {
			old[prev.Devices[i].Device] = &prev.Devices[i]
		}
	}

	snap := &SmartSnapshot{Devices: make([]SmartDevice, 0, len(devs))}
	seen := map[string]bool{}
	var errs, neverRead []error
	anyRead := false
	for _, d := range devs {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		label := smartDeviceLabel(d.Name, d.Type)
		if seen[label] {
			continue
		}
		seen[label] = true
		p := old[label]
		fail := func(err error) {
			err = fmt.Errorf("smartctl %s: %w", d.Name, err)
			if p != nil && p.Read {
				errs = append(errs, err)
			} else {
				neverRead = append(neverRead, err)
			}
		}

		devCtx, cancel := context.WithTimeout(ctx, s.Timeout)
		out, code, err := s.Run(devCtx, s.Path,
			"--json", "--info", "--health", "--attributes", "--log=error",
			"--tolerance=verypermissive", "--nocheck=standby", "--format=brief",
			"--device="+d.Type, d.Name)
		cancel()
		if err != nil {
			fail(err)
			code = -1
		}

		var dev SmartDevice
		if err == nil {
			var perr error
			dev, perr = parseSmartDevice(out)
			if perr != nil {
				fail(perr)
			}
			if perr == nil && code&(smartExitCmdLine|smartExitOpen) == 0 {
				anyRead = true
				dev.Device, dev.Name, dev.Type, dev.ExitStatus = label, d.Name, d.Type, code
				snap.Devices = append(snap.Devices, dev)
				continue
			}
		}
		dev = SmartDevice{}
		if p != nil {
			dev = *p
			anyRead = anyRead || p.Read
		}
		dev.Device, dev.Name, dev.Type, dev.ExitStatus = label, d.Name, d.Type, code
		snap.Devices = append(snap.Devices, dev)
	}
	if !anyRead {
		errs = append(errs, neverRead...)
	}
	return snap, errors.Join(errs...)
}

type scannedDevice struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

func parseSmartScan(out []byte) ([]scannedDevice, error) {
	var scan struct {
		Devices []scannedDevice `json:"devices"`
	}
	if err := json.Unmarshal(out, &scan); err != nil {
		return nil, fmt.Errorf("smartctl --scan-open: %w", err)
	}
	devs := scan.Devices[:0]
	for _, d := range scan.Devices {
		if d.Name != "" && d.Type != "" {
			devs = append(devs, d)
		}
	}
	return devs, nil
}

var devPrefix = regexp.MustCompile(`^/dev/(?:disk/by-id/|disk/by-path/|)`)

func smartDeviceLabel(name, typ string) string {
	label := strings.ReplaceAll(devPrefix.ReplaceAllString(name, ""), "/", "_")
	if strings.Contains(typ, ",") {
		label += "_" + strings.ReplaceAll(typ, ",", "_")
	}
	return label
}

type smartJSON struct {
	Smartctl struct {
		Messages []struct {
			String   string `json:"string"`
			Severity string `json:"severity"`
		} `json:"messages"`
	} `json:"smartctl"`
	Device struct {
		Type     string `json:"type"`
		Protocol string `json:"protocol"`
	} `json:"device"`
	ModelFamily     string `json:"model_family"`
	ModelName       string `json:"model_name"`
	SCSIModelName   string `json:"scsi_model_name"`
	SerialNumber    string `json:"serial_number"`
	FirmwareVersion string `json:"firmware_version"`
	UserCapacity    struct {
		Bytes uint64 `json:"bytes"`
	} `json:"user_capacity"`
	NVMeTotalCapacity uint64 `json:"nvme_total_capacity"`
	RotationRate      *int64 `json:"rotation_rate"`
	FormFactor        struct {
		Name string `json:"name"`
	} `json:"form_factor"`
	SmartStatus *struct {
		Passed bool `json:"passed"`
	} `json:"smart_status"`
	Temperature struct {
		Current *int64 `json:"current"`
	} `json:"temperature"`
	PowerOnTime *struct {
		Hours uint64 `json:"hours"`
	} `json:"power_on_time"`
	PowerCycleCount *uint64 `json:"power_cycle_count"`
	SCSIStartStop   *struct {
		Cycles *uint64 `json:"accumulated_start_stop_cycles"`
	} `json:"scsi_start_stop_cycle_counter"`
	ATAAttributes struct {
		Table []struct {
			ID     int    `json:"id"`
			Name   string `json:"name"`
			Value  int    `json:"value"`
			Worst  int    `json:"worst"`
			Thresh int    `json:"thresh"`
			Flags  struct {
				String     string `json:"string"`
				Prefailure bool   `json:"prefailure"`
			} `json:"flags"`
			Raw struct {
				Value int64 `json:"value"`
			} `json:"raw"`
		} `json:"table"`
	} `json:"ata_smart_attributes"`
	ATAErrorLog struct {
		Summary *struct {
			Count uint64 `json:"count"`
		} `json:"summary"`
	} `json:"ata_smart_error_log"`
	NVMe             *NVMeHealth `json:"nvme_smart_health_information_log"`
	SCSIGrownDefects *uint64     `json:"scsi_grown_defect_list"`
}

func parseSmartDevice(out []byte) (SmartDevice, error) {
	var j smartJSON
	if err := json.Unmarshal(out, &j); err != nil {
		return SmartDevice{}, err
	}
	for _, m := range j.Smartctl.Messages {
		if m.Severity == "error" {
			return SmartDevice{}, errors.New(m.String)
		}
	}
	d := SmartDevice{
		Read:             true,
		Interface:        strings.TrimSpace(j.Device.Type),
		Protocol:         strings.TrimSpace(j.Device.Protocol),
		ModelFamily:      strings.TrimSpace(j.ModelFamily),
		ModelName:        strings.TrimSpace(j.ModelName),
		Serial:           strings.TrimSpace(j.SerialNumber),
		Firmware:         strings.TrimSpace(j.FirmwareVersion),
		FormFactor:       strings.TrimSpace(j.FormFactor.Name),
		CapacityBytes:    j.UserCapacity.Bytes,
		TemperatureC:     j.Temperature.Current,
		PowerCycles:      j.PowerCycleCount,
		SCSIGrownDefects: j.SCSIGrownDefects,
		NVMe:             j.NVMe,
	}
	if d.ModelName == "" {
		d.ModelName = strings.TrimSpace(j.SCSIModelName)
	}
	if d.CapacityBytes == 0 {
		d.CapacityBytes = j.NVMeTotalCapacity
	}
	if j.RotationRate != nil && *j.RotationRate > 0 {
		d.RotationRate = j.RotationRate
	}
	if j.SmartStatus != nil {
		d.SmartPassed = &j.SmartStatus.Passed
	}
	if j.PowerOnTime != nil {
		d.PowerOnHours = &j.PowerOnTime.Hours
	}
	if d.PowerCycles == nil && j.SCSIStartStop != nil {
		d.PowerCycles = j.SCSIStartStop.Cycles
	}
	if j.ATAErrorLog.Summary != nil {
		d.ErrorLogCount = &j.ATAErrorLog.Summary.Count
	}
	for _, a := range j.ATAAttributes.Table {
		d.Attributes = append(d.Attributes, SmartAttribute{
			ID:         a.ID,
			Name:       strings.TrimSpace(a.Name),
			FlagsShort: strings.TrimSpace(a.Flags.String),
			Prefailure: a.Flags.Prefailure,
			Value:      a.Value,
			Worst:      a.Worst,
			Thresh:     a.Thresh,
			Raw:        a.Raw.Value,
		})
	}
	return d, nil
}
