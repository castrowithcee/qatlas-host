package hostchange

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-host/internal/host/vpnhub"
)

// stepVPNHub is the built-in step of the WireGuard hub, run as root by qhost itself:
//
//	config-write <address/length> <port>  makes the private key with "wg genkey" and creates the configuration of the
//	                                      interface with it, root only (0600). It never overwrites a file. The key
//	                                      lives in this process and that file only, never in an argument, the journal,
//	                                      an output or the state of the hub.
//	remove-file <config|sysctl|state>     deletes one of the files of the hub; a file that is gone counts as deleted.
const stepVPNHub = "vpn-hub"

// vpnRoot is put in front of the paths of the hub; tests point it at a temporary tree.
var vpnRoot = ""

func vpnPath(p string) string { return vpnRoot + p }

// wgGenKey makes a private key as root on the host; tests replace it.
var wgGenKey = func() (string, error) {
	out, err := exec.Command("wg", "genkey").Output()
	return strings.TrimSpace(string(out)), err
}

const (
	vpnFileConfig = "config"
	vpnFileSysctl = "sysctl"
	vpnFileState  = "state"
)

func vpnFilePath(kind string) (string, bool) {
	switch kind {
	case vpnFileConfig:
		return vpnPath(vpnhub.ConfigPath), true
	case vpnFileSysctl:
		return vpnPath(vpnhub.SysctlPath), true
	case vpnFileState:
		return vpnPath(vpnhub.StatePath), true
	}
	return "", false
}

func runVPNHubStep(c Command) error {
	bad := fmt.Errorf("built-in step %s has the wrong arguments", stepVPNHub)
	switch {
	case len(c.Argv) == 4 && c.Argv[1] == "config-write":
		addr, err := netip.ParsePrefix(c.Argv[2])
		port, perr := strconv.Atoi(c.Argv[3])
		if err != nil || !addr.Addr().Is4() || perr != nil || port < 1 || port > 65535 {
			return bad
		}
		return writeVPNConfig(addr, port)
	case len(c.Argv) == 3 && c.Argv[1] == "remove-file":
		path, ok := vpnFilePath(c.Argv[2])
		if !ok {
			return bad
		}
		return removeVPNFile(path)
	}
	return bad
}

func writeVPNConfig(addr netip.Prefix, port int) error {
	s := vpnhub.Settings{Network: addr.Masked(), Port: port}
	return createVPNConfig(s.Config)
}

// createVPNConfig makes a private key with wg genkey and creates the configuration of the interface with the content
// that config makes of it, root only (0600). It never overwrites a file.
func createVPNConfig(config func(privateKey string) []byte) error {
	key, err := wgGenKey()
	if err != nil {
		return fmt.Errorf("make the private key with wg genkey: %w", err)
	}
	if raw, err := base64.StdEncoding.DecodeString(key); err != nil || len(raw) != 32 {
		return errors.New("wg genkey did not return a private key")
	}
	return writeNewVPNConfig(config(key))
}

// writeNewVPNConfig creates the configuration of the interface with the content, root only (0600), never over a file.
func writeNewVPNConfig(content []byte) error {
	path := vpnPath(vpnhub.ConfigPath)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	dir, name, err := openParentDir(path)
	if err != nil {
		return err
	}
	defer unix.Close(dir)
	fd, err := unix.Openat(dir, name, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0o600)
	if err != nil {
		return fmt.Errorf("create %s (an existing file is never overwritten): %w", path, err)
	}
	f := os.NewFile(uintptr(fd), path)
	defer f.Close()
	if err = f.Chmod(0o600); err == nil {
		_, err = f.Write(content)
	}
	if err == nil {
		err = f.Sync()
	}
	if err != nil {
		_ = unlinkSame(dir, name, fd, 0)
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

func removeVPNFile(path string) error {
	dir, name, err := openParentDir(path)
	var missing missingFolderError
	if errors.As(err, &missing) {
		return nil
	}
	if err != nil {
		return err
	}
	defer unix.Close(dir)
	var st unix.Stat_t
	if err := unix.Fstatat(dir, name, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		if errors.Is(err, unix.ENOENT) {
			return nil
		}
		return err
	}
	if st.Mode&unix.S_IFMT != unix.S_IFREG {
		return Refusef("%s is not a regular file; it is not removed", path)
	}
	if err := unix.Unlinkat(dir, name, 0); err != nil && !errors.Is(err, unix.ENOENT) {
		return err
	}
	return nil
}
