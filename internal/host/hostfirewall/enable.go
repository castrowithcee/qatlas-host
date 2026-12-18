package hostfirewall

import (
	"io/fs"

	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

// ToEnable names the firewall qhost turns on where none leads the host: ufw on Debian and Ubuntu, firewalld on the RHEL
// family, empty on any other system.
func ToEnable(fsys fs.FS) string {
	if fsys == nil {
		return ""
	}
	be := pkgmgr.Detect(pkgmgr.Env{FS: fsys})
	switch {
	case be == nil:
		return ""
	case be.Name() == "apt":
		return "ufw"
	case be.Name() == "dnf":
		return "firewalld"
	}
	return ""
}
