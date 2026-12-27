package tui

import (
	"errors"
	"strings"
	"testing"
)

func TestFolderAddNamesTheSELinuxLabelBeforeTheQuestion(t *testing.T) {
	b := foldersBackend()
	b.host.selinux = "enforcing"
	m := newSettingsModel(t, b)
	send(m, addKeys(filesDir)...)
	tall(m)
	contains(t, m, "SELinux is enforcing", "container_file_t")
	noChange(t, b)
}

func TestFolderAddWithoutSELinuxNamesNoLabel(t *testing.T) {
	b := foldersBackend()
	m := newSettingsModel(t, b)
	send(m, addKeys(filesDir)...)
	if strings.Contains(m.View().Content, "container_file_t") {
		t.Fatal("a host without SELinux shows the label step")
	}
}

func TestFolderAddShowsAMissingSELinuxLabelAsAWarning(t *testing.T) {
	b := foldersBackend()
	b.host.selinux = "enforcing"
	b.host.grantErr = LabelWarning{Path: filesDir, Err: errors.New("semanage is not installed")}
	m := newSettingsModel(t, b)
	send(m, addKeys(filesDir)...)
	send(m, "y")
	if len(b.sourceAdds) != 1 {
		t.Fatalf("adds = %+v", b.sourceAdds)
	}
	if !strings.Contains(toldNotice(m), "its SELinux label was not set: semanage is not installed") {
		t.Fatalf("notice %q", toldNotice(m))
	}
}
