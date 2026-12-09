package hostchange

import (
	"errors"
	"slices"
	"strings"
)

// ErrNotRekeyable refuses RekeyStation: the key file holds no line of the station, more than one, or one in another
// form than pairing writes. Nothing is changed.
var ErrNotRekeyable = errors.New("the key file holds no single line of the control station in the form the host writes")

// RekeyStation swaps the key in the one line of the station id for the ed25519 public key blob and keeps every
// other byte of the key file, the options, the forced command and the role of that line included. It writes the file
// the way PairStation does and refuses with ErrNotRekeyable or ErrKeyInUse.
func RekeyStation(id, blob string) error {
	if !stationIDPattern.MatchString(id) || !validEd25519(blob) {
		return Argf("swapping a key needs the id of a control station and the blob of an ssh-ed25519 public key")
	}
	return rewriteStationKeys(systemFileOps, func(old []byte) ([]byte, error) { return rekeyLines(old, id, blob) })
}

func rekeyLines(content []byte, id, blob string) ([]byte, error) {
	var out []byte
	found := 0
	prefix := StationLinePrefix(id) + "ssh-ed25519 "
	for _, line := range strings.SplitAfter(string(content), "\n") {
		if slices.Contains(strings.Fields(line), blob) {
			return nil, ErrKeyInUse
		}
		if !strings.HasPrefix(line, StationLinePrefix(id)) {
			out = append(out, line...)
			continue
		}
		found++
		body, end := strings.CutSuffix(line, "\n")
		old, ok := strings.CutPrefix(body, prefix)
		old, read := strings.CutSuffix(old, " role=read")
		if !ok || !read || !validEd25519(old) {
			return nil, ErrNotRekeyable
		}
		out = append(out, prefix+blob+" role=read"...)
		if end {
			out = append(out, '\n')
		}
	}
	if found != 1 {
		return nil, ErrNotRekeyable
	}
	return out, nil
}
