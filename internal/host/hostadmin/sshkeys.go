package hostadmin

import (
	"bufio"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/crypto/ssh"
	"golang.org/x/sys/unix"
)

const maxAuthorizedKeysBytes = 1 << 20

// UserKeys are the authorized keys of one local user. Nil Keys means the file could not be read safely.
type UserKeys struct {
	Name string
	Keys []SSHKey
}

// AuthorizedKeys lists the authorized keys of every local user in the order of the passwd file. It reads only
// passwd and the users' files, so it needs no access to the shadow file.
func (h *Host) AuthorizedKeys() ([]UserKeys, error) {
	users, err := h.passwd()
	if err != nil {
		return nil, err
	}
	out := make([]UserKeys, 0, len(users))
	for _, p := range users {
		out = append(out, UserKeys{Name: p.name, Keys: readAuthorizedKeys(p.home)})
	}
	return out, nil
}

// readAuthorizedKeys lists the keys of a home directory by type, comment and fingerprint. A missing file
// is an empty list; a file that cannot be read safely is unknown (nil). Only a regular file is read, and
// neither .ssh nor the file is followed as a link, so the user cannot point the privileged read elsewhere.
func readAuthorizedKeys(home string) []SSHKey {
	if !filepath.IsAbs(home) {
		return nil
	}
	f, err := openAuthorizedKeys(home)
	if errors.Is(err, unix.ENOENT) {
		return []SSHKey{}
	}
	if err != nil {
		return nil
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil
	}
	keys := []SSHKey{}
	sc := bufio.NewScanner(io.LimitReader(f, maxAuthorizedKeysBytes))
	sc.Buffer(make([]byte, 0, 64<<10), maxAuthorizedKeysBytes)
	for sc.Scan() {
		key, comment, options, _, err := ssh.ParseAuthorizedKey(sc.Bytes())
		if err != nil {
			continue
		}
		k := SSHKey{Type: key.Type(), Comment: comment, Fingerprint: ssh.FingerprintSHA256(key)}
		if len(options) == 0 {
			k.Line = strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key))) + " " + comment
			k.Line = strings.TrimSpace(k.Line)
		}
		keys = append(keys, k)
	}
	if sc.Err() != nil {
		return nil
	}
	return keys
}

// openAuthorizedKeys opens home/.ssh/authorized_keys level by level; the home itself comes from passwd.
func openAuthorizedKeys(home string) (*os.File, error) {
	homeFD, err := unix.Open(home, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	defer unix.Close(homeFD)
	sshFD, err := unix.Openat(homeFD, ".ssh", unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	defer unix.Close(sshFD)
	fd, err := unix.Openat(sshFD, "authorized_keys", unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), filepath.Join(home, ".ssh", "authorized_keys")), nil
}
