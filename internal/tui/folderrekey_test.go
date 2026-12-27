package tui

import (
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

const (
	rekeyOld = "SHA256:exampleoldfingerprint"
	rekeyNew = "SHA256:examplenewfingerprint"
)

func changedProbe() control.RepoProbeResult {
	return control.RepoProbeResult{Host: "example.test", Port: "22", KeyType: "ssh-ed25519", PublicKey: "ssh-ed25519 AAAAexamplehostkey",
		Fingerprint: rekeyNew, Changed: true, PinnedFingerprint: rekeyOld}
}

func rekeyRootModel(t *testing.T, probe control.RepoProbeResult) (*Model, *fakeBackend) {
	t.Helper()
	b := foldersBackend()
	b.probe = probe
	m := newTestModel(t, i18n.English, b, wideWidth, 40)
	m.euid = func() int { return 0 }
	onFolder(t, m, stackDir)
	return m, b
}

// The new fingerprint has to be typed in: yes alone and a wrong fingerprint replace nothing, the right one asks
// the last question, and only its yes calls the service with both fingerprints.
func TestRekeyAsRootShowsBothFingerprintsAndNeedsTheTypedOne(t *testing.T) {
	m, b := rekeyRootModel(t, changedProbe())
	send(m, "H", "y")
	contains(t, m, "The host key of "+repoURL+" has changed", rekeyOld, rekeyNew)
	send(m, "y")
	if m.set.form == nil || m.set.form.kind != formRekey {
		t.Fatalf("no form for the new fingerprint:\n%s", m.render())
	}
	send(m, typed(rekeyOld)...)
	send(m, "ctrl+s")
	contains(t, m, "This is not the presented fingerprint.")
	if len(b.rekeys) != 0 {
		t.Fatalf("a wrong fingerprint replaced a key: %v", b.rekeys)
	}
	m.set.form = nil
	send(m, "H", "y", "y")
	send(m, typed(rekeyNew)...)
	send(m, "ctrl+s")
	contains(t, m, "Replace the pinned host key of")
	contains(t, m, repoURL)
	if len(b.rekeys) != 0 {
		t.Fatalf("the key was replaced before the last question: %v", b.rekeys)
	}
	send(m, "y")
	if len(b.rekeys) != 1 || b.rekeys[0] != (control.RepoRekeyArgs{URL: repoURL, From: rekeyOld, To: rekeyNew}) {
		t.Fatalf("rekeys %v", b.rekeys)
	}
	contains(t, m, "was replaced", rekeyOld, rekeyNew)
}

func TestRekeyOfAnUnchangedKeyOnlySays(t *testing.T) {
	probe := changedProbe()
	probe.Changed, probe.PinnedFingerprint = false, ""
	m, b := rekeyRootModel(t, probe)
	send(m, "H", "y")
	contains(t, m, "has not changed")
	if m.set.form != nil || len(b.rekeys) != 0 {
		t.Fatalf("form %v, rekeys %v", m.set.form, b.rekeys)
	}
}

func TestRekeyOfALocalFolderOnlySays(t *testing.T) {
	m, b := rekeyRootModel(t, changedProbe())
	onFolder(t, m, localDir)
	send(m, "H")
	contains(t, m, "no remote")
	if b.called("probechanged") != 0 {
		t.Fatal("the server was asked for a local folder")
	}
}

// Without root the probe and the replacement run as sudo qhost, each after a question that shows the command.
func TestRekeyWithoutRootRunsBothCommandsThroughSudo(t *testing.T) {
	b := foldersBackend()
	b.host = &fakeFolders{}
	m, f := sudoDetailModel(t, i18n.English, b, wideWidth, 40)
	f.report = `{"host":"example.test","port":"22","key_type":"ssh-ed25519","public_key":"ssh-ed25519 AAAAexamplehostkey",` +
		`"fingerprint":"` + rekeyNew + `","pinned":false,"changed":true,"pinned_fingerprint":"` + rekeyOld + `"}`
	onFolder(t, m, stackDir)
	send(m, "H")
	says(t, m, "sudo qhost repo probe --output json -- "+repoURL)
	send(m, "y")
	wantCommands(t, m, f, []string{"repo", "probe", "--output", "json", "--", repoURL})
	contains(t, m, rekeyOld, rekeyNew)
	f.report = `{"host":"example.test","port":"22","from":"` + rekeyOld + `","to":"` + rekeyNew + `","backup":"known_hosts.bak-1"}`
	send(m, "y")
	send(m, typed(rekeyNew)...)
	send(m, "ctrl+s")
	rekey := []string{"repo", "rekey", "--from", rekeyOld, "--to", rekeyNew, "--output", "json", "--", repoURL}
	says(t, m, "sudo qhost "+"repo rekey --from "+rekeyOld+" --to "+rekeyNew)
	send(m, "y")
	wantCommands(t, m, f, []string{"repo", "probe", "--output", "json", "--", repoURL}, rekey)
	if len(b.rekeys) != 0 || b.called("probechanged") != 0 {
		t.Fatal("the service was used directly")
	}
	contains(t, m, "was replaced")
}
