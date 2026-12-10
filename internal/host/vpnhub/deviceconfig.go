package vpnhub

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
)

// DeviceConfigOf is the configuration of a device inside what a change wrote to its output, which may hold more lines
// before and after it; empty when the output holds none. The configuration starts at [Interface] and ends with the last
// line that DeviceConfig writes.
func DeviceConfigOf(out []byte) []byte {
	start := bytes.Index(out, []byte("[Interface]\n"))
	if start < 0 {
		return nil
	}
	const last = "PersistentKeepalive = 25\n"
	end := bytes.Index(out[start:], []byte(last))
	if end < 0 {
		return nil
	}
	return bytes.Clone(out[start : start+end+len(last)])
}

// CheckConfigPath refuses a file that WriteConfigFile would not create: one that exists, also as a link, or one in a
// folder that does not.
func CheckConfigPath(path string) error {
	if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%s exists already; qhost never writes the configuration over a file", path)
	}
	if fi, err := os.Stat(filepath.Dir(path)); err != nil || !fi.IsDir() {
		return fmt.Errorf("the folder of %s does not exist", path)
	}
	return nil
}

// SudoOwner is the admin behind sudo, who gets the file of a device; 0 keeps it with the caller.
func SudoOwner() (uid, gid int) {
	uid, _ = strconv.Atoi(os.Getenv("SUDO_UID"))
	gid, _ = strconv.Atoi(os.Getenv("SUDO_GID"))
	return uid, gid
}

// WriteConfigFile creates the file of the configuration of a device: never over an existing file or a link, mode 0600,
// owned by uid and gid where uid is above 0. A file it could not finish is removed again.
func WriteConfigFile(path string, conf []byte, uid, gid int) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("the file was not written: %w", err)
	}
	err = f.Chmod(0o600)
	if err == nil && uid > 0 {
		err = f.Chown(uid, gid)
	}
	if err == nil {
		_, err = f.Write(conf)
	}
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(path)
		return fmt.Errorf("the file was not written: %w", err)
	}
	return nil
}
