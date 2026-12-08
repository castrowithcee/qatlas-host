package pkgmgr

import (
	"testing"
	"testing/fstest"
)

func TestDistroFacts(t *testing.T) {
	for name, c := range map[string]struct{ release, distro, codename string }{
		"debian":        {"ID=debian\nVERSION_CODENAME=bookworm\n", "debian", "bookworm"},
		"ubuntu":        {"ID=ubuntu\nID_LIKE=debian\nVERSION_CODENAME=noble\nUBUNTU_CODENAME=noble\n", "ubuntu", "noble"},
		"mint":          {"ID=linuxmint\nID_LIKE=\"ubuntu debian\"\nVERSION_CODENAME=wilma\nUBUNTU_CODENAME=noble\n", "ubuntu", "noble"},
		"raspbian":      {"ID=raspbian\nID_LIKE=debian\nVERSION_CODENAME=bookworm\n", "debian", "bookworm"},
		"no codename":   {"ID=debian\n", "", ""},
		"bad codename":  {"ID=debian\nVERSION_CODENAME=\"a b\"\n", "", ""},
		"rocky":         {"ID=rocky\nID_LIKE=\"rhel centos fedora\"\n", "", ""},
		"no os-release": {"", "", ""},
	} {
		fsys := fstest.MapFS{}
		if c.release != "" {
			fsys["etc/os-release"] = &fstest.MapFile{Data: []byte(c.release)}
		}
		if d, cn := DistroFacts(fsys); d != c.distro || cn != c.codename {
			t.Errorf("%s: %q %q", name, d, cn)
		}
	}
}
