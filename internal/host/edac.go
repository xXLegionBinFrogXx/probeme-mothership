package host

import (
	"path/filepath"
	"strconv"
)

type EDACController struct {
	Controller string
	CE         uint64
	UE         uint64
	CSRows     []EDACCSRow
}

type EDACCSRow struct {
	CSRow string
	CE    uint64
	UE    uint64
}

func readEDAC(sysPath string) ([]EDACController, error) {
	root := filepath.Join(sysPath, "devices", "system", "edac", "mc")
	ids, err := numberedDirs(root, "mc")
	if err != nil {
		return nil, err
	}
	mcs := make([]EDACController, 0, len(ids))
	for _, id := range ids {
		dir := filepath.Join(root, "mc"+strconv.Itoa(id))
		ce, err1 := readUint(filepath.Join(dir, "ce_count"))
		ue, err2 := readUint(filepath.Join(dir, "ue_count"))
		if err1 != nil || err2 != nil {
			continue
		}
		mc := EDACController{Controller: strconv.Itoa(id), CE: ce, UE: ue}
		rows, _ := numberedDirs(dir, "csrow")
		for _, r := range rows {
			rdir := filepath.Join(dir, "csrow"+strconv.Itoa(r))
			rce, err1 := readUint(filepath.Join(rdir, "ce_count"))
			rue, err2 := readUint(filepath.Join(rdir, "ue_count"))
			if err1 == nil && err2 == nil {
				mc.CSRows = append(mc.CSRows, EDACCSRow{CSRow: strconv.Itoa(r), CE: rce, UE: rue})
			}
		}
		mcs = append(mcs, mc)
	}
	return mcs, nil
}
