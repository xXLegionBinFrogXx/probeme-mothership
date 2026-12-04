// Package host reads health data libprobeme lacks, in raw kernel units.
package host

import (
	"errors"
	"io/fs"
)

type Reader struct {
	ProcPath string
	SysPath  string

	CPU   bool
	Hwmon bool
	EDAC  bool
	ZFS   bool
}

type Snapshot struct {
	CPU   *CPUInfo
	Hwmon []HwmonChip
	EDAC  []EDACController
	ZFS   *ZFSStats
}

func (r *Reader) Collect() (*Snapshot, error) {
	s := &Snapshot{}
	var errs []error
	if r.CPU {
		cpu, err := readCPUInfo(r.ProcPath, r.SysPath)
		s.CPU = cpu
		errs = appendErr(errs, "cpu", err)
	}
	if r.Hwmon {
		chips, err := readHwmon(r.SysPath)
		s.Hwmon = chips
		errs = appendErr(errs, "hwmon", err)
	}
	if r.EDAC {
		mcs, err := readEDAC(r.SysPath)
		s.EDAC = mcs
		errs = appendErr(errs, "edac", err)
	}
	if r.ZFS {
		zfs, err := readZFS(r.ProcPath)
		s.ZFS = zfs
		errs = appendErr(errs, "zfs", err)
	}
	return s, errors.Join(errs...)
}

type sectionError struct {
	section string
	err     error
}

func (e *sectionError) Error() string { return e.section + ": " + e.err.Error() }
func (e *sectionError) Unwrap() error { return e.err }

func appendErr(errs []error, section string, err error) []error {
	if err == nil || errors.Is(err, fs.ErrNotExist) {
		return errs
	}
	return append(errs, &sectionError{section, err})
}
