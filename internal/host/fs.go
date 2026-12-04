package host

import (
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

func readString(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(b)), nil
}

func readUint(path string) (uint64, error) {
	s, err := readString(path)
	if err != nil {
		return 0, err
	}
	return strconv.ParseUint(s, 10, 64)
}

func numberedDirs(dir, prefix string) ([]int, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var ids []int
	for _, e := range entries {
		rest, ok := strings.CutPrefix(e.Name(), prefix)
		if !ok {
			continue
		}
		if n, err := strconv.Atoi(rest); err == nil && n >= 0 {
			ids = append(ids, n)
		}
	}
	slices.Sort(ids)
	return ids, nil
}

var invalidLabelChars = regexp.MustCompile(`[^a-z0-9:_]`)

// cleanName mirrors node_exporter's cleanMetricName so chip labels match.
func cleanName(s string) string {
	return strings.Trim(invalidLabelChars.ReplaceAllLiteralString(strings.ToLower(strings.TrimSpace(s)), "_"), "_")
}
