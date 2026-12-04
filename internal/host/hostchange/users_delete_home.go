package hostchange

import (
	"errors"
	"io/fs"
	"os"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
)

// HomeRiskKind names one way deleting a home reaches beyond the user's own files.
type HomeRiskKind string

const (
	HomeSystemPath   HomeRiskKind = "system-path"
	HomeHoldsHome    HomeRiskKind = "holds-home"
	HomeLink         HomeRiskKind = "link"
	HomeNotDirectory HomeRiskKind = "not-directory"
	HomeForeignOwner HomeRiskKind = "foreign-owner"
)

// HomeRisk is one such way. Who names the accounts whose homes it holds, or the owner by name or else by UID.
type HomeRisk struct {
	Kind HomeRiskKind
	Who  []string
}

// HomeRisks reads what deleting the home of the user would reach beyond its own files. It reads only what any
// user may read, so the confirmation can name the risks before sudo is asked. A missing home is only checked
// as a path.
func HomeRisks(h *hostadmin.Host, name, home string) ([]HomeRisk, error) {
	rows, err := accountRows(h.PasswdPath)
	if err != nil {
		return nil, err
	}
	var risks []HomeRisk
	if h.Protected(home) {
		risks = append(risks, HomeRisk{Kind: HomeSystemPath})
	}
	uid, below := -1, strings.TrimSuffix(home, "/")+"/"
	var held []string
	for _, f := range rows {
		switch {
		case len(f) < 7:
		case f[0] == name:
			if id, err := strconv.Atoi(f[2]); err == nil {
				uid = id
			}
		case (f[5] == home || strings.HasPrefix(f[5], below)) && !slices.Contains(held, f[0]):
			held = append(held, f[0])
		}
	}
	if len(held) > 0 {
		risks = append(risks, HomeRisk{Kind: HomeHoldsHome, Who: held})
	}
	info, err := os.Lstat(home)
	if errors.Is(err, fs.ErrNotExist) {
		return risks, nil
	}
	if err != nil {
		return risks, err
	}
	if info.Mode()&fs.ModeSymlink != 0 {
		return append(risks, HomeRisk{Kind: HomeLink}), nil
	}
	if !info.IsDir() {
		risks = append(risks, HomeRisk{Kind: HomeNotDirectory})
	}
	if st, ok := info.Sys().(*syscall.Stat_t); ok && int(st.Uid) != uid {
		owner := strconv.FormatUint(uint64(st.Uid), 10)
		for _, f := range rows {
			if len(f) >= 7 && f[2] == owner {
				owner = f[0]
				break
			}
		}
		risks = append(risks, HomeRisk{Kind: HomeForeignOwner, Who: []string{owner}})
	}
	return risks, nil
}
