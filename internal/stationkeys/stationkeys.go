// Package stationkeys reads and writes the lines of the key file of the control station account. Each station is
// one line:
//
//	restrict,command="/usr/local/bin/qhost control serve <id>" <type> <key> [<comment>]
//
// The id and the forced command are the whole line before the key; no other option is accepted, so a line that
// anybody wrote differently grants nothing in the host service. The role is not part of the line: the only role
// is reading, and a later role goes into the comment, which is free text, until it needs more. The same lines
// serve the list and the removal of stations.
package stationkeys

import (
	"encoding/base64"
	"errors"
	"io"
	"regexp"
	"strings"
	"syscall"

	"golang.org/x/crypto/ssh"
	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/nofollow"
)

// MaxSize bounds the key file; a larger file is refused as a whole.
const MaxSize = 64 << 10

// Key is the line of one station.
type Key struct {
	ID      string
	Type    string
	Key     string
	Comment string
}

var (
	typePattern = regexp.MustCompile(`^[a-z0-9@.-]+$`)
	keyPattern  = regexp.MustCompile(`^[A-Za-z0-9+/]+=*$`)
)

func prefix() string { return `restrict,command="` + control.StationProgram + " control serve " }

// Line returns the line of k, without a newline.
func (k Key) Line() string {
	line := prefix() + k.ID + `" ` + k.Type + " " + k.Key
	if k.Comment != "" {
		line += " " + k.Comment
	}
	return line
}

// Fingerprint returns the SHA256 fingerprint of the key as ssh-keygen shows it, or "" when the key is no public
// key of a known type. It is all of the key that a list may show.
func (k Key) Fingerprint() string {
	blob, err := base64.StdEncoding.DecodeString(k.Key)
	if err != nil {
		return ""
	}
	pub, err := ssh.ParsePublicKey(blob)
	if err != nil {
		return ""
	}
	return ssh.FingerprintSHA256(pub)
}

// Parse reads one line of exactly the form of Key.Line. It reports false for a comment, an empty line and every
// other line, an id or key of another form and a comment with control characters included.
func Parse(line string) (Key, bool) {
	rest, ok := strings.CutPrefix(line, prefix())
	if !ok {
		return Key{}, false
	}
	id, rest, ok := strings.Cut(rest, `" `)
	if !ok || !control.ValidStationID(id) {
		return Key{}, false
	}
	f := strings.SplitN(rest, " ", 3)
	if len(f) < 2 || !typePattern.MatchString(f[0]) || !keyPattern.MatchString(f[1]) {
		return Key{}, false
	}
	k := Key{ID: id, Type: f[0], Key: f[1]}
	if len(f) == 3 {
		if strings.ContainsFunc(f[2], func(r rune) bool { return r < ' ' || r == 0x7f }) {
			return Key{}, false
		}
		k.Comment = f[2]
	}
	return k, true
}

// Read returns the stations in the key file below home, in file order; a line of another form is skipped. The
// file belongs to somebody else, so it is read without following a link, as a regular file of at most MaxSize
// owned by owner and writable by nobody else; anything else, a missing file included, is an error.
func Read(home string, owner uint32) ([]Key, error) {
	keys, _, err := ReadAll(home, owner)
	return keys, err
}

// ReadAll is Read that also returns the invitations of the key file, in file order.
func ReadAll(home string, owner uint32) ([]Key, []Invitation, error) {
	data, err := readFile(home, owner)
	if err != nil {
		return nil, nil, err
	}
	var keys []Key
	var invs []Invitation
	for _, line := range strings.Split(string(data), "\n") {
		if k, ok := Parse(line); ok {
			keys = append(keys, k)
		} else if inv, ok := ParseInvitation(line); ok {
			invs = append(invs, inv)
		}
	}
	return keys, invs, nil
}

// readFile reads the key file below home the way Read describes.
func readFile(home string, owner uint32) ([]byte, error) {
	dir, err := nofollow.Open(home, ".ssh")
	if err != nil {
		return nil, err
	}
	defer func() { _ = dir.Close() }()
	// O_NONBLOCK so that a FIFO in its place cannot hold the reader; it is refused below.
	f, err := dir.OpenFile("authorized_keys", unix.O_RDONLY|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	switch {
	case !info.Mode().IsRegular():
		return nil, errors.New("the key file is not a regular file")
	case !ok || st.Uid != owner:
		return nil, errors.New("the key file has another owner than expected")
	case info.Mode().Perm()&0o022 != 0:
		return nil, errors.New("the key file is writable by others")
	case info.Size() > MaxSize:
		return nil, errors.New("the key file is too large")
	}
	data, err := io.ReadAll(io.LimitReader(f, MaxSize+1))
	if err != nil || len(data) > MaxSize {
		return nil, errors.New("the key file cannot be read")
	}
	return data, nil
}
