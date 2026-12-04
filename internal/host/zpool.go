package host

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

type Zpool struct {
	Path    string
	Timeout time.Duration
	Run     Runner
}

type ZpoolSnapshot struct {
	Pools []ZPool
}

type ZPool struct {
	Name   string
	Health string

	SizeBytes        uint64
	AllocatedBytes   uint64
	FreeBytes        uint64
	FreeingBytes     uint64
	LeakedBytes      uint64
	FragmentationPct float64 // -1 when zpool prints "-"
	CapacityPct      float64
	DedupRatio       float64
	ReadOnly         bool

	Vdevs      []ZVdev
	DataErrors uint64
	Scan       ZScan
	StatusOK   bool
}

type ZVdev struct {
	Name      string
	State     string
	HasErrors bool
	Read      uint64
	Write     uint64
	Checksum  uint64
}

type ZScan struct {
	Function   string
	InProgress bool
	Errors     uint64
	LastEnd    time.Time
}

const zpoolListProps = "name,size,allocated,free,freeing,leaked,fragmentation,capacity,dedupratio,health,readonly"

func (z *Zpool) Collect(ctx context.Context) (*ZpoolSnapshot, error) {
	out, err := z.run(ctx, "list", "-Hp", "-o", zpoolListProps)
	if err != nil {
		return nil, err
	}
	pools, err := parseZpoolList(out)
	if err != nil {
		return nil, err
	}
	if len(pools) == 0 {
		return &ZpoolSnapshot{}, nil
	}

	out, err = z.run(ctx, "status", "-p")
	if err != nil {
		return &ZpoolSnapshot{Pools: pools}, err
	}
	status := parseZpoolStatus(out, time.Local)
	for i := range pools {
		if st, ok := status[pools[i].Name]; ok {
			pools[i].Vdevs, pools[i].DataErrors, pools[i].Scan = st.Vdevs, st.DataErrors, st.Scan
			pools[i].StatusOK = true
		}
	}
	return &ZpoolSnapshot{Pools: pools}, nil
}

func (z *Zpool) run(ctx context.Context, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, z.Timeout)
	defer cancel()
	out, code, err := z.Run(ctx, z.Path, args...)
	if err != nil {
		return nil, fmt.Errorf("zpool %s: %w", args[0], err)
	}
	if code != 0 {
		return nil, fmt.Errorf("zpool %s: exit status %d", args[0], code)
	}
	return out, nil
}

func parseZpoolList(out []byte) ([]ZPool, error) {
	var pools []ZPool
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if line == "" || strings.HasPrefix(line, "no pools available") {
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) != 11 {
			return nil, fmt.Errorf("zpool list: want 11 fields, got %d in %q", len(f), line)
		}
		p := ZPool{
			Name:             f[0],
			SizeBytes:        zNum(f[1]),
			AllocatedBytes:   zNum(f[2]),
			FreeBytes:        zNum(f[3]),
			FreeingBytes:     zNum(f[4]),
			LeakedBytes:      zNum(f[5]),
			FragmentationPct: zFloat(f[6], -1),
			CapacityPct:      zFloat(f[7], 0),
			DedupRatio:       zFloat(f[8], 1),
			Health:           f[9],
			ReadOnly:         f[10] == "on",
		}
		pools = append(pools, p)
	}
	return pools, nil
}

func zNum(s string) uint64 {
	v, _ := strconv.ParseUint(s, 10, 64)
	return v
}

func zFloat(s string, def float64) float64 {
	v, err := strconv.ParseFloat(strings.TrimRight(s, "%x"), 64)
	if err != nil {
		return def
	}
	return v
}

type zpoolStatus struct {
	Vdevs      []ZVdev
	DataErrors uint64
	Scan       ZScan
}

var (
	// Durations past a day print as "2 days 03:04:05".
	scanDone       = regexp.MustCompile(`^(scrub repaired|resilvered) \S+ in .+? with (\d+) errors on (.+)$`)
	scanInProgress = regexp.MustCompile(`^(scrub|resilver) in progress`)
	dataErrors     = regexp.MustCompile(`^(\d+) data errors`)
)

const zpoolTimeLayout = "Mon Jan _2 15:04:05 2006"

func parseZpoolStatus(out []byte, loc *time.Location) map[string]*zpoolStatus {
	pools := map[string]*zpoolStatus{}
	var (
		cur      *zpoolStatus
		inConfig bool
	)
	for _, raw := range strings.Split(string(out), "\n") {
		line := strings.TrimSpace(raw)
		key, val, isField := strings.Cut(line, ": ")
		if !isField && strings.HasSuffix(line, ":") {
			key, isField = strings.TrimSuffix(line, ":"), true
		}
		if isField && !strings.ContainsAny(key, " \t") {
			switch key {
			case "pool":
				cur = &zpoolStatus{}
				pools[val] = cur
				inConfig = false
				continue
			case "scan":
				if cur != nil {
					cur.Scan = parseScan(val, loc)
				}
				continue
			case "config":
				inConfig = false
				continue
			case "errors":
				if cur != nil {
					if m := dataErrors.FindStringSubmatch(val); m != nil {
						cur.DataErrors, _ = strconv.ParseUint(m[1], 10, 64)
					}
				}
				inConfig = false
				continue
			case "state", "status", "action", "see", "remove":
				inConfig = false
				continue
			}
		}
		if cur == nil {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) == 0 {
			inConfig = false
			continue
		}
		if fields[0] == "NAME" && len(fields) >= 2 && fields[1] == "STATE" {
			inConfig = true
			continue
		}
		if !inConfig || len(fields) < 2 {
			continue
		}
		v := ZVdev{Name: fields[0], State: fields[1]}
		if len(fields) >= 5 {
			r, e1 := strconv.ParseUint(fields[2], 10, 64)
			w, e2 := strconv.ParseUint(fields[3], 10, 64)
			c, e3 := strconv.ParseUint(fields[4], 10, 64)
			if e1 == nil && e2 == nil && e3 == nil {
				v.Read, v.Write, v.Checksum, v.HasErrors = r, w, c, true
			}
		}
		// An in-use spare is listed twice (under spare-N and as INUSE).
		if !slices.ContainsFunc(cur.Vdevs, func(x ZVdev) bool { return x.Name == v.Name }) {
			cur.Vdevs = append(cur.Vdevs, v)
		}
	}
	return pools
}

func parseScan(s string, loc *time.Location) ZScan {
	if m := scanInProgress.FindStringSubmatch(s); m != nil {
		return ZScan{Function: m[1], InProgress: true}
	}
	m := scanDone.FindStringSubmatch(s)
	if m == nil {
		return ZScan{}
	}
	sc := ZScan{Function: "scrub"}
	if m[1] == "resilvered" {
		sc.Function = "resilver"
	}
	sc.Errors, _ = strconv.ParseUint(m[2], 10, 64)
	if t, err := time.ParseInLocation(zpoolTimeLayout, strings.TrimSpace(m[3]), loc); err == nil {
		sc.LastEnd = t
	}
	return sc
}
