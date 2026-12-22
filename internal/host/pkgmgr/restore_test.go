package pkgmgr

import (
	"slices"
	"testing"
)

func TestInspectSource(t *testing.T) {
	const list, deb, repo = "/etc/apt/sources.list.d/demo.list", "/etc/apt/sources.list.d/demo.sources", "/etc/yum.repos.d/demo.repo"
	for _, c := range []struct {
		backend, file, text string
		ok                  bool
		keys                []string
	}{
		{"apt", list, "deb [arch=amd64 signed-by=/etc/apt/keyrings/a.asc] https://repo.example.org/apt stable main", true, []string{"/etc/apt/keyrings/a.asc"}},
		{"apt", list, "deb https://repo.example.org/apt stable main", false, nil},
		{"apt", list, "deb [signed-by=/root/a.asc] https://repo.example.org/apt stable main", false, []string{"/root/a.asc"}},
		{"apt", list, "deb [signed-by=/etc/apt/keyrings/a.asc] http://deb.debian.org/debian stable main", false, []string{"/etc/apt/keyrings/a.asc"}},
		{"apt", deb, "Types: deb\nURIs: https://repo.example.org/apt\nSuites: stable\nComponents: main\nSigned-By: /usr/share/keyrings/a.gpg\n", true, []string{"/usr/share/keyrings/a.gpg"}},
		{"apt", deb, "Types: deb\nURIs: https://repo.example.org/apt\nSuites: stable\nTrusted: yes\nSigned-By: /etc/apt/keyrings/a.asc\n", false, []string{"/etc/apt/keyrings/a.asc"}},
		{"apt", "/etc/apt/sources.list.d/qhost-x.sources", "", false, nil},
		{"dnf", repo, "[demo]\nbaseurl=https://repo.example.org/el/$releasever\ngpgcheck=1\ngpgkey=file:///etc/pki/rpm-gpg/KEY-$releasever\n", true, []string{"/etc/pki/rpm-gpg/KEY-10"}},
		{"dnf", repo, "[demo]\nbaseurl=https://repo.example.org/el\ngpgcheck=0\ngpgkey=https://repo.example.org/key\n", false, nil},
		{"dnf", "/etc/yum.repos.d/rocky.repo", "[baseos]\nbaseurl=https://x.example.org\n", false, nil},
	} {
		s := InspectSource(c.backend, c.file, "10", []byte(c.text))
		if (s.Problem == "") != c.ok || !slices.Equal(s.Keys, c.keys) {
			t.Errorf("%q: problem %q, keys %q", c.text, s.Problem, s.Keys)
		}
	}
}

func TestSystemPackage(t *testing.T) {
	for backend, names := range map[string][]string{
		"apt": {"linux-image-amd64", "grub-pc", "cloud-init", "qemu-guest-agent", "firmware-linux", "nvidia-driver"},
		"dnf": {"kernel-core", "kmod-demo", "grub2-efi-x64", "cloud-init", "linux-firmware"},
	} {
		for _, n := range names {
			if !SystemPackage(backend, n) {
				t.Errorf("%s %s is not left out", backend, n)
			}
		}
		for _, n := range []string{"htop", "linux-libc-dev", "util-linux", "kernelshark"} {
			if SystemPackage(backend, n) {
				t.Errorf("%s %s is left out", backend, n)
			}
		}
	}
}
