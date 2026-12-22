package recipes

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

func TestEPELKeysArePinnedPerMajorVersion(t *testing.T) {
	// The public keys of EPEL 9 (fingerprint FF8AD1344597106ECE813B918A3872BF3228467C) and EPEL 10
	// (7D8D15CBFC4E62688591FB2633D98517E37ED158), as the Fedora project publishes them.
	for major, sum := range map[string]string{
		"9":  "fcf0eab4f05a1c0de6363ac4b707600a27a9d774e9b491059e59e6921b255a84",
		"10": "de390fc168eae5ab2852e9e93d34a0b9ddf05cf9ce90ee28d97de26a4b1f6b93",
	} {
		files, err := Restic().Files("dnf", map[string]string{recipe.HostRHELMajor: major})
		if err != nil || len(files) != 2 {
			t.Fatalf("EPEL %s: %v %v", major, files, err)
		}
		want := recipe.Head + "[qhost-epel]\nname=qhost epel\nmetalink=https://mirrors.fedoraproject.org/metalink?repo=epel-" + major +
			"&arch=$basearch\nenabled=1\ngpgcheck=1\ngpgkey=file:///etc/pki/rpm-gpg/RPM-GPG-KEY-qhost-epel\n"
		if files[0].Path != "/etc/yum.repos.d/qhost-epel.repo" || string(files[0].Content) != want {
			t.Errorf("EPEL %s: %s: %q", major, files[0].Path, files[0].Content)
		}
		got := sha256.Sum256(files[1].Content)
		if files[1].Path != "/etc/pki/rpm-gpg/RPM-GPG-KEY-qhost-epel" || hex.EncodeToString(got[:]) != sum {
			t.Errorf("EPEL %s: the key is not the pinned one: %s %x", major, files[1].Path, got)
		}
	}
}

func TestEPELStepWritesNothingForAptAndRefusesAnUnknownMajor(t *testing.T) {
	for _, name := range []string{"restic", "borg", "fzf", "micro"} {
		rec, _ := Default().Get(name)
		if files, err := rec.Files("apt", nil); err != nil || len(files) != 0 {
			t.Errorf("%s on apt: %v %v", name, files, err)
		}
		if _, err := rec.Files("dnf", map[string]string{recipe.HostRHELMajor: "8"}); !errors.Is(err, recipe.ErrNoEPELKey) {
			t.Errorf("%s on release 8: %v", name, err)
		}
		if !rec.InstallableOn("dnf") {
			t.Errorf("%s is not installable on dnf", name)
		}
	}
}
