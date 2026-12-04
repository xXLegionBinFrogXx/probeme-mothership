package host

import (
	"bufio"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

type ZFSStats struct {
	ARC   map[string]uint64
	Pools []ZFSPoolState
}

type ZFSPoolState struct {
	Pool  string
	State string
}

const kstatUint64 = "4"

func readZFS(procPath string) (*ZFSStats, error) {
	root := filepath.Join(procPath, "spl", "kstat", "zfs")
	f, err := os.Open(filepath.Join(root, "arcstats"))
	if err != nil {
		return nil, err
	}
	defer f.Close()

	z := &ZFSStats{ARC: parseKstat(f)}

	states, _ := filepath.Glob(filepath.Join(root, "*", "state"))
	for _, p := range states {
		st, err := readString(p)
		if err != nil || st == "" {
			continue
		}
		z.Pools = append(z.Pools, ZFSPoolState{
			Pool:  filepath.Base(filepath.Dir(p)),
			State: strings.ToLower(st),
		})
	}
	slices.SortFunc(z.Pools, func(a, b ZFSPoolState) int { return strings.Compare(a.Pool, b.Pool) })
	return z, nil
}

func parseKstat(f *os.File) map[string]uint64 {
	out := map[string]uint64{}
	sc := bufio.NewScanner(f)
	inTable := false
	for sc.Scan() {
		parts := strings.Fields(sc.Text())
		if !inTable {
			inTable = len(parts) == 3 && parts[0] == "name" && parts[1] == "type" && parts[2] == "data"
			continue
		}
		if len(parts) != 3 || parts[1] != kstatUint64 {
			continue
		}
		if v, err := strconv.ParseUint(parts[2], 10, 64); err == nil {
			out[parts[0]] = v
		}
	}
	return out
}
