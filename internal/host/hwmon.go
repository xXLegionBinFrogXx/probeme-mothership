package host

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

type HwmonChip struct {
	// node_exporter label from the device path; hwmonN numbering is unstable.
	Chip    string
	Name    string
	Sensors []HwmonSensor
}

type HwmonSensor struct {
	Sensor string
	Type   string
	Label  string
	Values map[string]int64
}

var hwmonProps = map[string][]string{
	"temp":  {"input", "max", "crit", "alarm", "crit_alarm"},
	"fan":   {"input", "min", "alarm", "fault"},
	"in":    {"input", "min", "max", "alarm"},
	"power": {"input", "average"},
}

var hwmonFile = regexp.MustCompile(`^(temp|fan|in|power)([0-9]+)_([a-z_]+)$`)

func readHwmon(sysPath string) ([]HwmonChip, error) {
	root := filepath.Join(sysPath, "class", "hwmon")
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}

	type entry struct {
		dir, base, name string
	}
	var (
		list      []entry
		baseCount = map[string]int{}
		pairCount = map[string]int{}
	)
	for _, e := range entries {
		dir := filepath.Join(root, e.Name())
		if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
			continue
		}
		base := hwmonBaseName(dir)
		if base == "" {
			continue
		}
		name, _ := readString(filepath.Join(dir, "name"))
		list = append(list, entry{dir, base, name})
		baseCount[base]++
		pairCount[base+"\x00"+name]++
	}

	chips := make([]HwmonChip, 0, len(list))
	for _, e := range list {
		chip := e.base
		if baseCount[e.base] > 1 {
			suffix := cleanName(e.name)
			if suffix == "" || pairCount[e.base+"\x00"+e.name] > 1 {
				suffix = cleanName(filepath.Base(e.dir))
			}
			chip += "_" + suffix
		}
		sensors := readHwmonSensors(e.dir)
		if len(sensors) == 0 {
			continue
		}
		chips = append(chips, HwmonChip{Chip: chip, Name: cleanName(e.name), Sensors: sensors})
	}
	slices.SortFunc(chips, func(a, b HwmonChip) int { return strings.Compare(a.Chip, b.Chip) })
	return chips, nil
}

func hwmonBaseName(dir string) string {
	if dev, err := filepath.EvalSymlinks(filepath.Join(dir, "device")); err == nil {
		parent, devName := filepath.Split(dev)
		devType := filepath.Base(strings.TrimRight(parent, "/"))
		cn, ct := cleanName(devName), cleanName(devType)
		if cn != "" && ct != "" {
			return ct + "_" + cn
		}
		if cn != "" {
			return cn
		}
	}
	if name, err := readString(filepath.Join(dir, "name")); err == nil && cleanName(name) != "" {
		return cleanName(name)
	}
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return ""
	}
	return cleanName(filepath.Base(resolved))
}

func readHwmonSensors(dir string) []HwmonSensor {
	byName := map[string]*HwmonSensor{}
	for _, d := range []string{dir, filepath.Join(dir, "device")} {
		entries, err := os.ReadDir(d)
		if err != nil {
			continue
		}
		for _, e := range entries {
			m := hwmonFile.FindStringSubmatch(e.Name())
			if m == nil || e.IsDir() {
				continue
			}
			typ, sensor, prop := m[1], m[1]+m[2], m[3]
			if prop != "label" && !slices.Contains(hwmonProps[typ], prop) {
				continue
			}
			s := byName[sensor]
			if s == nil {
				s = &HwmonSensor{Sensor: sensor, Type: typ, Values: map[string]int64{}}
				byName[sensor] = s
			}
			raw, err := readString(filepath.Join(d, e.Name()))
			if err != nil {
				continue
			}
			if prop == "label" {
				s.Label = strings.ToValidUTF8(raw, "\uFFFD")
				continue
			}
			if v, err := strconv.ParseInt(raw, 10, 64); err == nil {
				s.Values[prop] = v
			}
		}
	}

	out := make([]HwmonSensor, 0, len(byName))
	for _, s := range byName {
		if len(s.Values) > 0 {
			out = append(out, *s)
		}
	}
	slices.SortFunc(out, func(a, b HwmonSensor) int {
		if c := strings.Compare(a.Type, b.Type); c != 0 {
			return c
		}
		x, _ := strconv.Atoi(strings.TrimPrefix(a.Sensor, a.Type))
		y, _ := strconv.Atoi(strings.TrimPrefix(b.Sensor, b.Type))
		return x - y
	})
	return out
}
