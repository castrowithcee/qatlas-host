package tui

import (
	"crypto/ed25519"
	"crypto/rand"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

func TestProfilesPageShowsTheKeysOfAStepBeforeItRuns(t *testing.T) {
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	k, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	line := strings.TrimSuffix(string(ssh.MarshalAuthorizedKey(k)), "\n") + " demokey"
	step := control.ProfileStep{Action: hostchange.ActionUserAddKey, Args: []string{"alice"}, Keys: []string{line}}
	for lang, want := range map[i18n.Lang]string{i18n.English: "SSH key of alice", i18n.German: "SSH-Schlüssel von alice"} {
		m, _ := driftModel(t, lang, &fakeCompare{res: control.ProfileCompareResult{Blocks: []control.ProfileDrift{
			drift("admin", profile.StatusDiffers, profile.AdminKeyMissing+"demo", step)}}})
		m.set.profilePage.eff.Blocks = []profile.Source{{Block: "admin", Layer: profile.LayerBase}}
		m.hostReg = hostchange.Default()
		m.askDrift()
		if m.modal == nil {
			t.Fatalf("no question: %s", toldFailure(m))
		}
		contains(t, m, want, "demokey")
	}
	m, f := driftModel(t, i18n.English, &fakeCompare{res: control.ProfileCompareResult{Blocks: []control.ProfileDrift{
		drift("admin", profile.StatusDiffers, profile.AdminUserMissing+"alice",
			control.ProfileStep{Action: hostchange.ActionUserCreate, Args: []string{"alice", "admin"}, Keys: []string{line}, Password: true})}}})
	m.set.profilePage.eff.Blocks = []profile.Source{{Block: "admin", Layer: profile.LayerBase}}
	m.askDrift()
	if m.set.form == nil || m.set.form.kind != formProfilePassword || m.modal != nil || len(f.reqs) != 0 {
		t.Fatalf("no password form before the question:\n%s", m.render())
	}
	m.hostReg = hostchange.Default()
	m.submitDriftPassword(m.set.form, map[kittui.FieldID]kittui.FormValue{fieldUserFirst: {Text: "demo-password"}, fieldUserRepeat: {Text: "demo-password"}})
	if m.modal == nil || strings.Contains(m.render(), "demo-password") {
		t.Fatalf("no question, or the password is shown: %s", toldFailure(m))
	}
	contains(t, m, "SSH key of alice")
}
