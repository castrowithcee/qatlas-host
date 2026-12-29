package tui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The values the tests type into masked fields. They are invented; every flow checks that they reach the
// service and appear on no screen.
const (
	hiddenA = "hidden-AAAA-1111-example"
	hiddenB = "hidden-BBBB-2222-example"
)

const (
	repoURL     = "ssh://git.example.test/ops/stacks.git"
	stackDir    = "/srv/stacks-example"
	fingerprint = "SHA256:ExampleFingerprintForTestsOnly0000000000"
)

// settingsBackend is the demo host with its settings.
func settingsBackend() *fakeBackend {
	b := demoBackend()
	b.probe = control.RepoProbeResult{Host: "example.test", Port: "22", KeyType: "ssh-ed25519", Fingerprint: fingerprint}
	b.window = control.WindowResult{Days: []string{"sun"}, Start: "03:00", Duration: "2h", Zone: "UTC", Origin: control.WindowOriginHost, NextOpening: at(31, 3, 0)}
	b.creds = []control.CredentialInfo{{Name: "registry.docker.io", Modified: at(30, 9, 0)}, {Name: "github.com", Modified: at(29, 9, 0)}}
	b.notify = []control.NotifyChannelInfo{
		{Name: "ops-hook", Type: control.NotifyWebhook, Events: []string{"failed", "rolled-back"}},
		{Name: "ops-mail", Type: control.NotifySMTP, Host: "mail.example.test", Port: 587, Security: "starttls",
			From: "qhost@example.test", To: []string{"ops@example.test"},
			ImmediateEvents: []string{"failed"}},
	}
	return b
}

// typed is the keys of a text typed into a field.
func typed(s string) []string { return strings.Split(s, "") }

func seq(parts ...[]string) []string { return slices.Concat(parts...) }

func keys(k ...string) []string { return k }

// The ways to a page of the Settings area from the Stacks area: the area opens on the General form; up leaves
// it for the sub-tab line, the arrows choose a sub-tab, and down enters its content.
var (
	toSubtabs  = keys("go:settings", "up")
	toGeneral  = keys("go:settings")
	toCreds    = keys("tab:deployment/credentials", "down")
	toSchedule = keys("tab:platform/schedule", "down")
	toWindow   = keys("tab:deployment/window")
	toNotify   = keys("tab:deployment/notifications", "down")
)

// The ways to the folders in the Stacks area: the area itself, and the key view of the first folder.
var (
	toFolders = keys("go:stacks")
	toKey     = keys("go:stacks", "up", "e")
)

func newSettingsModel(t *testing.T, b *fakeBackend) *Model {
	t.Helper()
	return newTestModel(t, i18n.English, b, wideWidth, 41) // one row more for the section line of the stack detail
}

// sendHidden sends keys and checks after each that no screen shows a hidden value.
func sendHidden(t *testing.T, m *Model, hidden []string, keys ...string) {
	t.Helper()
	for _, k := range keys {
		send(m, k)
		noLeak(t, m.render(), hidden...)
	}
}

func noLeak(t *testing.T, screen string, hidden ...string) {
	t.Helper()
	for _, h := range hidden {
		if strings.Contains(screen, h) {
			t.Fatalf("a hidden value is on the screen:\n%s", screen)
		}
	}
}

func contains(t *testing.T, m *Model, want ...string) {
	t.Helper()
	screen := m.render()
	for _, w := range want {
		// A window and a toast wrap their text.
		if !strings.Contains(screen, w) && !strings.Contains(shown(m), w) {
			t.Fatalf("the screen lacks %q:\n%s", w, screen)
		}
	}
}

func TestSettingsAreaShowsItsPagesAsSubtabs(t *testing.T) {
	m := newSettingsModel(t, settingsBackend())
	send(m, "go:settings")
	contains(t, m, "General", "Schedule", "Host channels", "Storage", "Areas", "theme")
	if screen := m.render(); strings.Contains(screen, "Profiles") {
		t.Fatalf("Settings still offers Profiles:\n%s", screen)
	}
	send(m, "tab:deployment/credentials")
	contains(t, m, "Stacks", "Runs", "Containers", "Proposals", "Credentials", "Maintenance window", "Notifications", "Webhooks", "Backups")
	if screen := m.render(); strings.Contains(screen, "Stack folders") || strings.Contains(screen, "Deploy key") {
		t.Fatalf("a sub-tab offers a page that lives in Stacks:\n%s", screen)
	}
	if n := len(settingsPages); n != 13 {
		t.Fatalf("%d pages", n)
	}
	// Every page shows its content as soon as its sub-tab is chosen, without enter.
	for _, c := range []struct {
		step string
		page settingsPage
		want string
	}{{"tab:platform/general", pageGeneral, "theme"}, {"right", pageSchedule, "Anchor"}, {"right", pageHostNotify, "ops-hook"},
		{"right", pageStorage, "No store could be read"}, {"right", pageAreas, "Deployment"}, {"right", pageGeneral, "theme"},
		{"left", pageAreas, "Deployment"}, {"left", pageStorage, "No store could be read"}, {"left", pageHostNotify, "ops-hook"},
		{"tab:deployment/credentials", pageCreds, "registry.docker.io"}, {"right", pageWindow, "Maintenance window"},
		{"right", pageNotify, "ops-hook"}, {"right", pageHooks, "not set up"}, {"right", pageBackups, "before a run"},
		{"right", pageLimits, "Stacks in total"}, {"left", pageBackups, "before a run"}, {"left", pageHooks, "not set up"}, {"left", pageNotify, "ops-mail"}} {
		send(m, c.step)
		if m.set.page != c.page || m.focus() != kittui.ZoneSubtabs {
			t.Fatalf("page %q, zone %s", m.set.page, m.focus())
		}
		contains(t, m, c.want)
	}
}

func TestEscInASettingsPageLeadsToTheSubtabLineThenToTheTabLine(t *testing.T) {
	m := newSettingsModel(t, settingsBackend())
	send(m, toCreds...)
	wantZone(t, m, kittui.ZoneRows)
	send(m, "esc")
	wantZone(t, m, kittui.ZoneSubtabs)
	if m.area != areaSettings || m.set.page != pageCreds {
		t.Fatalf("area %s page %q", m.area, m.set.page)
	}
	send(m, "esc")
	wantZone(t, m, kittui.ZoneTabs)
	if m.area != areaSettings || m.set.page != pageCreds {
		t.Fatalf("area %s page %q", m.area, m.set.page)
	}
}

func TestDeployKeyIsGeneratedFromTheFormAndShown(t *testing.T) {
	b := keyBackend()
	m := newSettingsModel(t, b)
	send(m, toKey...)
	contains(t, m, "No deploy key yet")
	send(m, "e", "pick:next", "esc", "y")
	if m.set.form == nil || m.set.form.form.Changed() || len(b.actions()) != 0 {
		t.Fatalf("a discarded form acted: %v", b.actions())
	}
	send(m, "e", "pick:next", "ctrl+s", "y")
	if got := b.actions(); !slices.Equal(got, []string{"keygen:" + stackDir}) {
		t.Fatalf("calls = %v", got)
	}
	send(m, "enter")
	contains(t, m, "ssh-ed25519 AAAAC3", "SHA256:ExampleKey")
}

func TestDeployKeyIsShownWhenOneExists(t *testing.T) {
	b := keyBackend()
	b.key = &control.KeyResult{PublicKey: "ssh-ed25519 AAAAexamplekey qhost", Fingerprint: fingerprint}
	m := newSettingsModel(t, b)
	send(m, toKey...)
	contains(t, m, "ssh-ed25519 AAAAexamplekey qhost", fingerprint)
}

func TestRegistryCredentialNames(t *testing.T) {
	for host, want := range map[string]string{
		"docker.io":                  "registry.docker.io",
		"Docker.IO":                  "registry.docker.io",
		"index.docker.io":            "registry.docker.io",
		"registry-1.docker.io":       "registry.docker.io",
		"ghcr.io":                    "registry.ghcr.io",
		"Registry.Example.test:5000": "registry.registry.example.test-5000",
		" reg.example.test ":         "registry.reg.example.test",
		"":                           "",
		"two words":                  "",
		"reg.example.test/path":      "",
		"https://reg.example.test":   "",
		"reg.example.test:":          "",
		"reg.example.test:port":      "",
		"-bad.example.test":          "",
	} {
		got, ok := registryCredentialName(host)
		if got != want || ok != (want != "") {
			t.Errorf("registryCredentialName(%q) = %q, %v; want %q", host, got, ok, want)
		}
	}
}

func TestCredentialIsSetWithADerivedNameAndNeverShown(t *testing.T) {
	b := settingsBackend()
	m := newSettingsModel(t, b)
	hidden := []string{hiddenA}
	send(m, toCreds...)
	send(m, "n")
	sendHidden(t, m, hidden, "down")
	sendHidden(t, m, hidden, typed("Registry.Example.test:5000")...)
	sendHidden(t, m, hidden, "down")
	sendHidden(t, m, hidden, typed("alice")...)
	sendHidden(t, m, hidden, "down")
	sendHidden(t, m, hidden, typed(hiddenA)...)
	contains(t, m, strings.Repeat("•", 24))
	sendHidden(t, m, hidden, "ctrl+s")
	contains(t, m, "registry.registry.example.test-5000")
	if len(b.credSets) != 0 {
		t.Fatal("stored before the confirmation")
	}
	sendHidden(t, m, hidden, "y")
	if len(b.credSets) != 1 || b.credSets[0].Name != "registry.registry.example.test-5000" || b.credSets[0].Value != "alice:"+hiddenA {
		t.Fatalf("stored %+v", b.credSets)
	}
	contains(t, m, "registry.registry.example.test-5000")
}

func TestGitHubTokenCredentialTakesOnlyTheToken(t *testing.T) {
	b := settingsBackend()
	m := newSettingsModel(t, b)
	hidden := []string{hiddenA}
	send(m, toCreds...)
	send(m, "n", "pick:next")
	// The registry fields stay empty and are not asked for.
	sendHidden(t, m, hidden, "down", "down", "down")
	sendHidden(t, m, hidden, typed(hiddenA)...)
	sendHidden(t, m, hidden, "ctrl+s")
	contains(t, m, "github.com")
	sendHidden(t, m, hidden, "y")
	if len(b.credSets) != 1 || b.credSets[0] != (control.CredentialSetArgs{Name: "github.com", Value: hiddenA}) {
		t.Fatalf("stored %+v", b.credSets)
	}
}

func TestCredentialFormRefusesWhatCannotBeStored(t *testing.T) {
	b := settingsBackend()
	m := newSettingsModel(t, b)
	send(m, toCreds...)
	send(m, "n", "ctrl+s")
	contains(t, m, "no registry host", "user is required", "4 to 8192")
	send(m, "esc", "n", "down")
	send(m, typed("reg.example.test")...)
	send(m, "down")
	send(m, typed("al:ice")...)
	send(m, "down")
	send(m, typed(hiddenA)...)
	send(m, "ctrl+s")
	contains(t, m, "holds no colon")
	if m.modal != nil || len(b.credSets) != 0 {
		t.Fatal("a refused form went on")
	}
	noLeak(t, m.render(), hiddenA)
}

func TestCredentialIsDeletedAfterConfirmation(t *testing.T) {
	b := settingsBackend()
	m := newSettingsModel(t, b)
	send(m, toCreds...)
	send(m, "d", "n")
	if len(b.actions()) != 0 {
		t.Fatalf("calls %v", b.actions())
	}
	send(m, "d", "y")
	if got := b.actions(); !slices.Equal(got, []string{"creddel:registry.docker.io"}) {
		t.Fatalf("calls = %v", got)
	}
	send(m, "esc")
	if strings.Contains(m.render(), "registry.docker.io") {
		t.Errorf("the deleted credential is still listed:\n%s", m.render())
	}
}

func TestNotificationsAreListedWithoutSecrets(t *testing.T) {
	m := newSettingsModel(t, settingsBackend())
	send(m, toNotify...)
	contains(t, m, "ops-hook", "webhook", "failed,rolled-back", "ops-mail", "mail.example.test:587")
}

func TestWebhookChannelIsAddedWithMaskedSecrets(t *testing.T) {
	b := settingsBackend()
	m := newSettingsModel(t, b)
	hidden := []string{hiddenA, hiddenB}
	send(m, toNotify...)
	send(m, "n")
	sendHidden(t, m, hidden, typed("deploy-hook")...)
	// The type is a webhook, and the first event is ticked.
	sendHidden(t, m, hidden, "down", "down", "space", "ctrl+s")
	contains(t, m, "Webhook URL", "Signing key")
	sendHidden(t, m, hidden, typed(hiddenA)...)
	sendHidden(t, m, hidden, "down")
	sendHidden(t, m, hidden, typed(hiddenB)...)
	sendHidden(t, m, hidden, "ctrl+s")
	contains(t, m, "deploy-hook")
	if len(b.adds) != 0 {
		t.Fatal("added before the confirmation")
	}
	sendHidden(t, m, hidden, "y")
	if len(b.adds) != 1 {
		t.Fatalf("adds = %+v", b.adds)
	}
	got := b.adds[0]
	if got.Name != "deploy-hook" || got.Type != "webhook" || got.Secret != hiddenA || got.Key != hiddenB ||
		!slices.Equal(got.Events, []string{"succeeded"}) {
		t.Fatalf("add = %+v", got)
	}
	send(m, "enter")
	contains(t, m, "deploy-hook")
}

func TestSMTPChannelTakesItsSettings(t *testing.T) {
	b := settingsBackend()
	m := newSettingsModel(t, b)
	hidden := []string{hiddenA}
	send(m, toNotify...)
	send(m, "n")
	send(m, typed("alerts")...)
	send(m, "down", "pick:next", "pick:next", "pick:next", "ctrl+s")
	contains(t, m, "SMTP host", "Password")
	send(m, typed("mail.example.test")...)
	send(m, "down")
	send(m, typed("2525")...)
	send(m, "down", "pick:next", "down") // tls
	send(m, typed("qd")...)
	send(m, "down")
	send(m, typed(hiddenA)...)
	send(m, "down")
	send(m, typed("qhost@example.test")...)
	send(m, "down")
	send(m, typed("ops@example.test, dev@example.test")...)
	sendHidden(t, m, hidden, "ctrl+s", "y")
	if len(b.adds) != 1 {
		t.Fatalf("adds = %+v", b.adds)
	}
	want := control.NotifyAddArgs{Name: "alerts", Type: "smtp", Host: "mail.example.test", Port: 2525, Security: "tls", User: "qd",
		Secret: hiddenA, From: "qhost@example.test", To: []string{"ops@example.test", "dev@example.test"}}
	got := b.adds[0]
	if got.Name != want.Name || got.Type != want.Type || got.Host != want.Host || got.Port != want.Port || got.Security != want.Security ||
		got.User != want.User || got.Secret != want.Secret || got.From != want.From || !slices.Equal(got.To, want.To) {
		t.Fatalf("add = %+v, want %+v", got, want)
	}
}

func TestChannelFormsRefuseWhatTheServiceWouldRefuse(t *testing.T) {
	b := settingsBackend()
	m := newSettingsModel(t, b)
	send(m, toNotify...)
	send(m, "n", "ctrl+s")
	contains(t, m, "1 to 32 characters")
	send(m, typed("Bad Name")...)
	send(m, "ctrl+s")
	contains(t, m, "1 to 32 characters")
	send(m, "esc", "y", "n")
	send(m, typed("hook")...)
	send(m, "down", "pick:next", "ctrl+s", "ctrl+s") // slack without a URL
	contains(t, m, "4 to 8192")
	if m.modal != nil || len(b.adds) != 0 {
		t.Fatal("a refused channel went on")
	}
	// A password without a user is refused for smtp.
	send(m, "esc", "y", "n")
	send(m, typed("mail")...)
	send(m, "down", "pick:next", "pick:next", "pick:next", "ctrl+s")
	send(m, typed("mail.example.test")...)
	send(m, "down", "down", "down", "down")
	send(m, typed(hiddenA)...)
	send(m, "ctrl+s")
	contains(t, m, "password needs a user")
	noLeak(t, m.render(), hiddenA)
}

func TestChannelTestAndRemovalAskFirst(t *testing.T) {
	b := settingsBackend()
	m := newSettingsModel(t, b)
	send(m, toNotify...)
	send(m, "t", "n", "d", "n")
	if len(b.actions()) != 0 {
		t.Fatalf("calls %v", b.actions())
	}
	send(m, "t", "y")
	contains(t, m, "ops-hook was delivered")
	send(m, "enter", "down", "d", "y")
	if got := b.actions(); !slices.Equal(got, []string{"notifytest:ops-hook", "notifyremove:ops-mail"}) {
		t.Fatalf("calls = %v", got)
	}
	send(m, "enter")
	if strings.Contains(m.render(), "ops-mail") {
		t.Errorf("the removed channel is still listed:\n%s", m.render())
	}
}

func TestServiceFailuresOfSettingsAreShownWithoutAValue(t *testing.T) {
	b := settingsBackend()
	b.errs["credset:registry.reg.example.test"] = control.NewError(control.CodeInvalid, "the credential store refused the write")
	m := newSettingsModel(t, b)
	send(m, toCreds...)
	send(m, "n", "down")
	send(m, typed("reg.example.test")...)
	send(m, "down")
	send(m, typed("alice")...)
	send(m, "down")
	send(m, typed(hiddenA)...)
	send(m, "ctrl+s", "y")
	contains(t, m, "the credential store refused the write")
	if m.set.form == nil {
		t.Fatal("the form was dropped by a failed write")
	}
	noLeak(t, m.render(), hiddenA)
}

func TestSettingsKeysDoNothingOutsideTheirPage(t *testing.T) {
	b := settingsBackend()
	m := newSettingsModel(t, b)
	send(m, "d", "e", "b", "F", "O")
	if m.modal != nil || m.set.form != nil || len(b.actions()) != 0 {
		t.Fatal("a settings key acted in the Stacks area")
	}
	send(m, toSubtabs...)
	send(m, "right")
	send(m, "b", "F", "O", "t")
	if m.modal != nil || m.set.form != nil && m.set.form.kind != formSchedule || len(b.actions()) != 0 || m.set.page != pageSchedule {
		t.Fatalf("a settings key acted outside its page: page %q", m.set.page)
	}
}

func TestWritesRefuseAKeyWhileOneIsUnderWay(t *testing.T) {
	b := settingsBackend()
	m := newSettingsModel(t, b)
	m.folders = &fakeFolders{}
	send(m, toFolders...)
	send(m, "n")
	send(m, typed(stackDir)...)
	cmd := press(m, "ctrl+s")
	if !m.set.busy {
		t.Fatal("no write under way")
	}
	// A key while the inspection runs changes nothing.
	press(m, "x", "esc")
	if m.set.form == nil {
		t.Fatal("the form was closed under a write")
	}
	drain(m, cmd)
	if m.set.busy {
		t.Fatal("still busy")
	}
}

// fakeFolders records the host side of adding a stack folder. plans are the permission plans by folder; a
// folder without one needs none.
type fakeFolders struct {
	absent   bool
	readOnly bool
	grantErr error
	// selinux is the mode of SELinux the host reports; empty where it is not active.
	selinux string
	plans   map[string]PermPlan
	calls   []string
	// engines, when set, adds what the rootless engines tell to an answer.
	engines func(control.SourceInspectResult) control.SourceInspectResult
	// enginesFor is engines for the engine the call was addressed to.
	enginesFor func(engine string, res control.SourceInspectResult) control.SourceInspectResult
}

// engineSuffix is the engine the call was addressed to, as a suffix of a recorded call; none for the default.
func engineSuffix(ctx context.Context) string {
	if e := EngineOf(ctx); e != "" {
		return "@" + e
	}
	return ""
}

func (f *fakeFolders) Missing(dir string) (bool, error) {
	f.calls = append(f.calls, "missing:"+dir)
	return f.absent, nil
}

func (f *fakeFolders) Grant(ctx context.Context, dir string, create bool) error {
	f.calls = append(f.calls, fmt.Sprintf("grant:%s:%t%s", dir, create, engineSuffix(ctx)))
	return f.grantErr
}

func (f *fakeFolders) SELinuxMode() string { return f.selinux }

func (f *fakeFolders) PlanPermissions(ctx context.Context, res control.SourceInspectResult) (PermPlan, error) {
	f.calls = append(f.calls, "plan:"+res.Path+engineSuffix(ctx))
	return f.plans[res.Path], nil
}

func (f *fakeFolders) ApplyPermissions(ctx context.Context, p PermPlan) error {
	f.calls = append(f.calls, fmt.Sprintf("apply:%d%s", p.Changed, engineSuffix(ctx)))
	return nil
}

func (f *fakeFolders) SecureGit(ctx context.Context, dir string) (int, error) {
	f.calls = append(f.calls, "secure:"+dir+engineSuffix(ctx))
	return 4, nil
}

func (f *fakeFolders) ReadOnly(path string) (bool, error) {
	f.calls = append(f.calls, "readonly:"+path)
	return f.readOnly, nil
}

func (f *fakeFolders) Engines(ctx context.Context, res control.SourceInspectResult) control.SourceInspectResult {
	if f.enginesFor != nil {
		return f.enginesFor(EngineOf(ctx), res)
	}
	if f.engines != nil {
		return f.engines(res)
	}
	return res
}

// changes are the calls that changed the host.
func (f *fakeFolders) changes() []string {
	var out []string
	for _, c := range f.calls {
		if strings.HasPrefix(c, "grant:") || strings.HasPrefix(c, "apply:") {
			out = append(out, c)
		}
	}
	return out
}

func TestScheduleDaysInUILanguage(t *testing.T) {
	week := []string{"mon", "tue", "wed", "thu", "fri", "sat", "sun"}
	for _, c := range []struct {
		days []string
		want string
	}{{week, "Tage: mo,di,mi,do,fr,sa,so -> mo"}, {[]string{"mon", "thu", "x"}, "Tage: mo,do,x -> mo"}} {
		b := settingsBackend()
		info := defaultSchedule()
		for i := range info.Places {
			info.Places[i].Days = c.days
		}
		b.setSchedule(info)
		m := newTestModel(t, i18n.German, b, wideWidth, settingsRows)
		send(m, seq(toSchedule, keys("tab", "tab"))...)
		for range 30 {
			send(m, "backspace")
		}
		send(m, typed("mon")...)
		send(m, "ctrl+s")
		contains(t, m, c.want)
	}
}
