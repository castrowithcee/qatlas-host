package hostkey

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-kit/configfile"
)

// ErrNotPinned means the host has no entry with the key the caller named as the old one.
var ErrNotPinned = errors.New("the host is not pinned with the given old key")

// entryHosts splits a known_hosts line into its host patterns and the fingerprint of its key; ok is false for
// comments, markers and lines that are no entry.
func entryHosts(line string) (hosts []string, fingerprint string, ok bool) {
	fields := strings.Fields(line)
	if len(fields) < 3 || strings.HasPrefix(fields[0], "#") || strings.HasPrefix(fields[0], "@") {
		return nil, "", false
	}
	pub, _, _, _, err := ssh.ParseAuthorizedKey([]byte(fields[1] + " " + fields[2]))
	if err != nil {
		return strings.Split(fields[0], ","), "", true
	}
	return strings.Split(fields[0], ","), ssh.FingerprintSHA256(pub), true
}

// PinnedFingerprints lists the fingerprints of the keys the file holds for the host.
func PinnedFingerprints(path, host, port string) ([]string, error) {
	data, err := readKnownHosts(path)
	if err != nil {
		return nil, err
	}
	pattern := Pattern(host, port)
	var out []string
	for _, line := range strings.Split(string(data), "\n") {
		hosts, fp, ok := entryHosts(line)
		if ok && fp != "" && slices.Contains(hosts, pattern) {
			out = append(out, fp)
		}
	}
	return out, nil
}

// Replace swaps the pinned key of the host: it needs an entry of the host with the fingerprint from, removes
// every entry of the host and pins to instead. Other hosts of a shared line stay. The old file stays next to
// the new one as a backup, whose path is returned; with ErrNotPinned nothing is written. The caller serialises
// calls and has checked that the server presents to.
func Replace(path, host, port, from string, to Key) (backup string, err error) {
	data, err := readKnownHosts(path)
	if err != nil {
		return "", err
	}
	pattern := Pattern(host, port)
	var kept []string
	found := false
	for _, line := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		hosts, fp, ok := entryHosts(line)
		if !ok || !slices.Contains(hosts, pattern) {
			kept = append(kept, line)
			continue
		}
		found = found || fp == from
		var rest []string
		for _, h := range hosts {
			if h != pattern {
				rest = append(rest, h)
			}
		}
		if len(rest) > 0 {
			f := strings.Fields(line)
			kept = append(kept, strings.Join(rest, ",")+" "+strings.Join(f[1:], " "))
		}
	}
	if !found {
		return "", ErrNotPinned
	}
	backup = fmt.Sprintf("%s.bak-%d", path, time.Now().UnixNano())
	if err := configfile.WriteNewPrivateFile(backup, data); err != nil {
		return "", fmt.Errorf("write known_hosts backup: %w", err)
	}
	kept = append(kept, pattern+" "+to.Authorized)
	return backup, writeAtomic(path, strings.Join(kept, "\n")+"\n")
}
