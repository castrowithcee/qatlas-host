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

func TestRHELFacts(t *testing.T) {
	for osr, want := range map[string][2]string{
		"ID=rocky\nVERSION_ID=\"9.4\"\n":      {"rocky", "9"},
		"ID=\"almalinux\"\nVERSION_ID=10.0\n": {"almalinux", "10"},
		"ID=rhel\nVERSION_ID=\"9.4\"\n":       {"rhel", "9"},
		"ID=fedora\nVERSION_ID=42\n":          {"", ""},
		"ID=debian\nVERSION_ID=12\n":          {"", ""},
	} {
		d, m := RHELFacts(fstest.MapFS{"etc/os-release": {Data: []byte(osr)}})
		if d != want[0] || m != want[1] {
			t.Errorf("%q: %s %s, want %v", osr, d, m, want)
		}
	}
	if d, m := RHELFacts(fstest.MapFS{}); d != "" || m != "" {
		t.Errorf("no os-release: %s %s", d, m)
	}
}
