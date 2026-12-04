package host

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

type CPUInfo struct {
	CPUs             []CPU
	CoreThrottles    []Throttle
	PackageThrottles []Throttle
}

type CPU struct {
	ID        string
	Package   string
	Core      string
	Vendor    string
	Family    string
	Model     string
	ModelName string
	Microcode string
	Stepping  string
	CacheSize string
	Freq      CPUFreq
}

type CPUFreq struct {
	ScalingCurKHz uint64
	ScalingMinKHz uint64
	ScalingMaxKHz uint64
	MinKHz        uint64
	MaxKHz        uint64
}

type Throttle struct {
	Package string
	Core    string
	Count   uint64
}

func readCPUInfo(procPath, sysPath string) (*CPUInfo, error) {
	raw, err := os.ReadFile(filepath.Join(procPath, "cpuinfo"))
	if err != nil {
		return nil, err
	}
	info := &CPUInfo{CPUs: parseCPUInfo(string(raw))}

	cpuRoot := filepath.Join(sysPath, "devices", "system", "cpu")
	coreSeen := map[[2]string]bool{}
	pkgSeen := map[string]bool{}
	for i := range info.CPUs {
		c := &info.CPUs[i]
		dir := filepath.Join(cpuRoot, "cpu"+c.ID)
		if v, err := readString(filepath.Join(dir, "topology", "physical_package_id")); err == nil {
			c.Package = v
		}
		if v, err := readString(filepath.Join(dir, "topology", "core_id")); err == nil {
			c.Core = v
		}
		c.Freq = readCPUFreq(filepath.Join(dir, "cpufreq"))

		tdir := filepath.Join(dir, "thermal_throttle")
		if key := [2]string{c.Package, c.Core}; !coreSeen[key] {
			if n, err := readUint(filepath.Join(tdir, "core_throttle_count")); err == nil {
				coreSeen[key] = true
				info.CoreThrottles = append(info.CoreThrottles, Throttle{Package: c.Package, Core: c.Core, Count: n})
			}
		}
		if !pkgSeen[c.Package] {
			if n, err := readUint(filepath.Join(tdir, "package_throttle_count")); err == nil {
				pkgSeen[c.Package] = true
				info.PackageThrottles = append(info.PackageThrottles, Throttle{Package: c.Package, Count: n})
			}
		}
	}
	return info, nil
}

func readCPUFreq(dir string) CPUFreq {
	read := func(name string) uint64 {
		v, _ := readUint(filepath.Join(dir, name))
		return v
	}
	return CPUFreq{
		ScalingCurKHz: read("scaling_cur_freq"),
		ScalingMinKHz: read("scaling_min_freq"),
		ScalingMaxKHz: read("scaling_max_freq"),
		MinKHz:        read("cpuinfo_min_freq"),
		MaxKHz:        read("cpuinfo_max_freq"),
	}
}

func parseCPUInfo(s string) []CPU {
	var (
		cpus []CPU
		kv   = map[string]string{}
	)
	flush := func() {
		if id, ok := kv["processor"]; ok {
			if _, err := strconv.Atoi(id); err == nil {
				cpus = append(cpus, cpuFromKV(id, kv))
			}
		}
		clear(kv)
	}
	for _, line := range strings.Split(s, "\n") {
		if strings.TrimSpace(line) == "" {
			flush()
			continue
		}
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		kv[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}
	flush()
	slices.SortStableFunc(cpus, func(a, b CPU) int {
		x, _ := strconv.Atoi(a.ID)
		y, _ := strconv.Atoi(b.ID)
		return x - y
	})
	return cpus
}

func cpuFromKV(id string, kv map[string]string) CPU {
	c := CPU{
		ID:        id,
		Package:   kv["physical id"],
		Core:      kv["core id"],
		Vendor:    kv["vendor_id"],
		Family:    kv["cpu family"],
		Model:     kv["model"],
		ModelName: kv["model name"],
		Microcode: kv["microcode"],
		Stepping:  kv["stepping"],
		CacheSize: kv["cache size"],
	}
	if c.Vendor == "" {
		c.Vendor = kv["CPU implementer"]
		c.Family = kv["CPU architecture"]
		c.Model = kv["CPU part"]
		c.Stepping = kv["CPU revision"]
	}
	return c
}
