package stationquery

import (
	"bufio"
	"encoding/json"
	"io"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/keyescrow"
)

// askBackupKeys asks for the backup keys encrypted to this station, after the fixed questions: whatever is wrong with the
// answer leaves this reading unavailable and nothing else. Whether a key can be read is left to the caller, which has the
// key of this station for it. It reports whether the answer was a line of its own, so that the next question can be asked.
func askBackupKeys(in io.Writer, br *bufio.Reader, res *Result) bool {
	raw, err := roundTrip(in, br, control.StationBackupKeysCommand)
	if err != nil || raw == nil {
		return err == nil
	}
	var k control.StationBackupKeysResult
	if json.Unmarshal(raw, &k) == nil && br.Buffered() == 0 && plausibleBackupKeys(k) {
		res.BackupKeys = Reading[control.StationBackupKeysResult]{Available: true, Value: k}
	}
	return true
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
