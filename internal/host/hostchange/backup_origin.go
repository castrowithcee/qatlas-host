package hostchange

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
)

// stepBackupOrigin runs after a restore to the old place has filled the private folder: it compares the machine-id in
// the snapshot with that of this host and, unless they match, removes the parts of /etc that belong to another server
// from the private folder (Argv[1:] are the paths the restore brings back to the old place).
const stepBackupOrigin = "backup-origin"

// machineIDPath is the file that tells which server a snapshot comes from; tests replace hostMachineID.
const machineIDPath = "/etc/machine-id"

var hostMachineID = machineIDPath

// hostRoot is put before a path of this host when links are resolved; tests replace it.
var hostRoot = ""

var machineIDForm = regexp.MustCompile(`^[0-9a-f]{32}$`)

type foreignLock struct{ path, reason string }

const (
	reasonDisks    = "it names the disks of the old server; a UUID that is not here keeps the start in emergency mode, without SSH"
	reasonNetwork  = "it holds the addresses and the MAC of the network of the old server"
	reasonResolver = "the network of this server writes it"
	reasonID       = "it must be unique for each machine"
	reasonCloud    = "it belongs to the provider, and cloud-init sets up each new server on its own"
	reasonBoot     = "it depends on the disks and the hardware of the old server"
	reasonAccounts = "the accounts and their folders belong to the old server; restored, the file locks out the admin of this one"
	reasonCreds    = "it is encrypted with the key of the old server, which this one lacks"
	reasonPackages = "it comes from the installation of this server"
	reasonSELinux  = "it is generated anew, and qhost sets its own rules"
)

// foreignLocks are the parts of /etc that never come back to their old place from another server. The list is the
// contract of 'restore': a part is added here only with its reason.
var foreignLocks = []foreignLock{
	{"/etc/fstab", reasonDisks}, {"/etc/crypttab", reasonDisks}, {"/etc/mdadm", reasonDisks}, {"/etc/mdadm.conf", reasonDisks}, {"/etc/lvm", reasonDisks},
	{"/etc/network", reasonNetwork}, {"/etc/netplan", reasonNetwork}, {"/etc/systemd/network", reasonNetwork},
	{"/etc/NetworkManager/system-connections", reasonNetwork}, {"/etc/sysconfig/network-scripts", reasonNetwork},
	{"/etc/resolv.conf", reasonResolver},
	{"/etc/machine-id", reasonID},
	{"/etc/cloud", reasonCloud},
	{"/etc/default/grub", reasonBoot}, {"/etc/kernel", reasonBoot}, {"/etc/initramfs-tools", reasonBoot}, {"/etc/modprobe.d", reasonBoot}, {"/etc/dracut.conf.d", reasonBoot},
	{"/etc/passwd", reasonAccounts}, {"/etc/group", reasonAccounts}, {"/etc/shadow", reasonAccounts}, {"/etc/gshadow", reasonAccounts},
	{"/etc/subuid", reasonAccounts}, {"/etc/subgid", reasonAccounts},
	{"/etc/credstore.encrypted", reasonCreds},
	{aptDir, reasonPackages}, {"/etc/dpkg", reasonPackages}, {"/etc/dnf", reasonPackages}, {"/etc/alternatives", reasonPackages},
	{"/etc/selinux", reasonSELinux},
}

// Of /etc/apt only the sources and keys that are not the distribution's come back.
const aptDir = "/etc/apt"

var distroSources = map[string]bool{"ubuntu.sources": true, "debian.sources": true}

func aptKept(p string) bool {
	return p == aptDir || lexicallyUnder(aptDir+"/keyrings", p) || lexicallyUnder(aptDir+"/trusted.gpg.d", p) ||
		(lexicallyUnder(aptDir+"/sources.list.d", p) && !distroSources[path.Base(p)])
}

// foreignReason is why p, a path or a folder, is not restored to its old place from another server; "" when it is.
func foreignReason(p string) string {
	for _, l := range foreignLocks {
		if lexicallyUnder(l.path, p) {
			if l.path == aptDir && aptKept(p) {
				return ""
			}
			return l.reason
		}
	}
	return ""
}

// touchesForeignLock tells whether p is locked, lies in a locked part or holds one.
func touchesForeignLock(p string) bool {
	if foreignReason(p) != "" {
		return true
	}
	for _, l := range foreignLocks {
		if lexicallyUnder(p, l.path) {
			return true
		}
	}
	return false
}

// originPaths are the paths that come back to their old place and touch a locked part.
func originPaths(items []restoreItem) []string {
	var ps []string
	for _, it := range items {
		if it.Dest == it.Path && touchesForeignLock(it.Path) {
			ps = append(ps, it.Path)
		}
	}
	return ps
}

// originExtract makes the machine-id come with a restore, so that the origin can be told whatever the person named.
// restic takes it with the paths, since it reports success for a path the snapshot lacks. borg warns with exit code 1
// for a pattern that matches nothing, which would fail the whole extract, so borg gets a command of its own after the
// extract that tolerates exactly that warning: a snapshot without the file then counts as another server's.
func originExtract(name string, t backuptarget.Target, snapshot string, paths []string, items []restoreItem) ([]string, []Command) {
	if len(originPaths(items)) == 0 {
		return paths, nil
	}
	if t.Program() != backuptarget.ToolBorg {
		return append(append([]string{}, paths...), machineIDPath), nil
	}
	argv := backuptarget.UnitArgv(name, t, "restore", func(r backuptarget.Repo) []string { return r.Extract(snapshot, RestoreStage, machineIDPath) })
	// shortcut: the warning is told by its text, so a borg that words it differently aborts the restore, which is safe.
	const script = `e=$("$@" 2>&1); rc=$?; printf '%s\n' "$e"; [ "$rc" -eq 0 ] && exit 0; ` +
		`[ "$rc" -eq 1 ] && printf '%s' "$e" | grep -q 'never matched' && exit 0; exit "$rc"`
	return paths, []Command{{Argv: append([]string{"sh", "-c", script, "sh"}, argv...)}}
}

// originSteps is the step after the extract that holds back the parts of another server; none for a restore that touches no locked part.
func originSteps(items []restoreItem) []Command {
	ps := originPaths(items)
	if len(ps) == 0 {
		return nil
	}
	return []Command{{Argv: append([]string{stepBackupOrigin}, ps...), Builtin: true}}
}

// originNote is what the question says about the locked parts below the paths, which is all that is known before the
// repository is read: the origin of the snapshot is decided at the run.
func originNote(items []restoreItem) string {
	ps := originPaths(items)
	if len(ps) == 0 {
		return ""
	}
	var groups []string
	seen := map[string]bool{}
	for _, l := range foreignLocks {
		if seen[l.reason] {
			continue
		}
		var parts []string
		for _, m := range foreignLocks {
			if m.reason != l.reason {
				continue
			}
			for _, p := range ps {
				if lexicallyUnder(p, m.path) || lexicallyUnder(m.path, p) {
					parts = append(parts, m.path)
					break
				}
			}
		}
		seen[l.reason] = true
		if len(parts) > 0 {
			groups = append(groups, strings.Join(parts, ", ")+" ("+l.reason+")")
		}
	}
	return " The snapshot counts as from this server only when its " + machineIDPath + " is the one of this host; a different or missing one counts as another server's. " +
		"Then the parts of another server are left out of the restore to the old place, each named in the output, and one named by itself is refused: " +
		strings.Join(groups, "; ") + ". Restoring into another folder always brings them."
}

func machineIDOf(file string) string {
	info, err := os.Lstat(file)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 64 {
		return ""
	}
	b, err := os.ReadFile(file)
	if err != nil || !machineIDForm.Match(bytes.TrimSpace(b)) {
		return ""
	}
	return string(bytes.TrimSpace(b))
}

// runBackupOriginStep holds back what belongs to another server, or refuses a part that is named by itself.
func runBackupOriginStep(c Command) ([]byte, error) {
	bad := fmt.Errorf("built-in step %s has the wrong arguments", c.Argv[0])
	if len(c.Argv) < 2 {
		return nil, bad
	}
	for _, p := range c.Argv[1:] {
		if checkRestorePath(p) != nil {
			return nil, bad
		}
	}
	here := machineIDOf(hostMachineID)
	if here != "" && here == machineIDOf(unpackStage+machineIDPath) {
		return []byte("the snapshot is from this server: nothing is left out\n"), nil
	}
	for _, p := range c.Argv[1:] {
		if reason := foreignReason(p); reason != "" {
			return nil, Refusef("%s is not restored to its old place: %s. The snapshot is not from this server (its %s is not the one of this host, or it has none). "+
				"Restore it into another folder instead, and take over what you need by hand", p, reason, machineIDPath)
		}
	}
	var out bytes.Buffer
	for _, p := range c.Argv[1:] {
		if err := holdBack(p, &out); err != nil {
			return nil, err
		}
		if err := checkPlacesThroughLinks(p); err != nil {
			return nil, err
		}
	}
	return out.Bytes(), nil
}

// holdBack removes the locked parts below p from the private folder and says which.
func holdBack(p string, out *bytes.Buffer) error {
	root := unpackStage + p
	return filepath.WalkDir(root, func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		host := strings.TrimPrefix(name, unpackStage)
		if reason := foreignReason(host); reason != "" {
			fmt.Fprintf(out, "left out %s: %s\n", host, reason)
			if err := os.RemoveAll(name); err != nil {
				return err
			}
			if d.IsDir() {
				return fs.SkipDir // SkipDir on a file would skip the rest of its folder
			}
		}
		return nil
	})
}

// checkPlacesThroughLinks refuses an entry that would reach a locked part through a link that lies on this host, as a
// folder of the old place that is a link into one. Only folders are followed: the copy replaces a link that stands where
// a file goes, so a dangling one there is no reason to refuse.
func checkPlacesThroughLinks(p string) error {
	return filepath.WalkDir(unpackStage+p, func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		host := strings.TrimPrefix(name, unpackStage)
		var real string
		if d.IsDir() {
			real, err = realPlace(host)
		} else if real, err = realPlace(path.Dir(host)); err == nil {
			real = path.Join(real, path.Base(host))
		}
		if err != nil {
			return Refusef("%s cannot be resolved on this host: %v", host, err)
		}
		if reason := foreignReason(real); reason != "" {
			return Refusef("%s leads through a link to %s, which is not restored from another server: %s", host, real, reason)
		}
		return nil
	})
}

// realPlace is where p would land on this host: the nearest folder that exists with its links resolved, then the rest.
func realPlace(p string) (string, error) {
	dir, rest := p, ""
	for {
		if _, err := os.Lstat(hostRoot + dir); err == nil || dir == "/" {
			break
		}
		rest = path.Join(path.Base(dir), rest)
		dir = path.Dir(dir)
	}
	real, err := filepath.EvalSymlinks(hostRoot + dir)
	if err != nil {
		return "", err
	}
	return path.Join(strings.TrimPrefix(real, hostRoot), rest), nil
}
