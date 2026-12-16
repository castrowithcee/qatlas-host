package stationquery

import (
	"bufio"
	"encoding/json"
	"io"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/keyescrow"
)

// askBackupKeys asks for the backup keys encrypted to this station, as the last question of the session: whatever is
// wrong with the answer then leaves this reading unavailable and nothing else. Whether a key can be read is left to
// the caller, which has the key of this station for it.
func askBackupKeys(in io.Writer, br *bufio.Reader, res *Result) {
	raw, err := roundTrip(in, br, control.StationBackupKeysCommand)
	if err != nil || raw == nil {
		return
	}
	var k control.StationBackupKeysResult
	if json.Unmarshal(raw, &k) == nil && br.Buffered() == 0 && plausibleBackupKeys(k) {
		res.BackupKeys = Reading[control.StationBackupKeysResult]{Available: true, Value: k}
	}
}

// plausibleBackupKeys reports whether k is within bounds and names each target once and in the form of a target.
func plausibleBackupKeys(k control.StationBackupKeysResult) bool {
	if len(k.Targets) > control.MaxBackupKeyTargets || (!k.Kept && len(k.Targets) > 0) {
		return false
	}
	seen := map[string]bool{}
	for _, t := range k.Targets {
		if !control.ValidBackupTarget(t.Target) || seen[t.Target] || len(t.Sealed) > keyescrow.MaxSealed {
			return false
		}
		seen[t.Target] = true
	}
	return true
}
