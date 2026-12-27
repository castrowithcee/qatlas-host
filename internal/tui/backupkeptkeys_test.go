package tui

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// Invented recipients; they are no keys of anyone.
const (
	demoRecipientOffice = "age1officeexampleonly"
	demoRecipientLab    = "age1labexampleonly"
)

// keptStations are two stations that keep the backup keys and one that does not.
func keptStations() *fakeStations {
	return &fakeStations{list: control.StationListResult{Stations: []control.StationInfo{
		{ID: "office", Role: control.StationRoleRead, KeepsBackupKeys: true, BackupKeyRecipient: demoRecipientOffice},
		{ID: "lab", Role: control.StationRolePropose, KeepsBackupKeys: true, BackupKeyRecipient: demoRecipientLab},
		{ID: "guest", Role: control.StationRoleRead},
	}}}
}

// keptModel is the Backups targets page with the stations above and the kept keys given: disk is kept by office
// only, offsite by both.
func keptModel(t *testing.T, lang i18n.Lang, width, rows int, kept backuptarget.KeptKeys) (*Model, *fakeRoot) {
	t.Helper()
	m := newTestModel(t, lang, demoBackend(), width, rows)
	m.euid = func() int { return 1000 }
	f := &fakeRoot{report: appliedReport(hostchange.ActionBackupKeepKeys)}
	m.root = f.hook()
	st := testBackupTargets(t)
	m.bk.src = func() (backuptarget.State, error) { return st, nil }
	m.bk.kept.src = func() (backuptarget.KeptKeys, error) { return kept, nil }
	m.hostStations = keptStations()
	send(m, "go:backups")
	return m, f
}

func keptFile() backuptarget.KeptKeys {
	return backuptarget.KeptKeys{Format: backuptarget.KeptKeysFormat, Targets: map[string]map[string]string{
		"disk":    {demoRecipientOffice: "sealed-example"},
		"offsite": {demoRecipientOffice: "sealed-example", demoRecipientLab: "sealed-example"},
	}}
}

func TestBackupTargetsNameWhoKeepsEachKeyAndOfferToKeepTheOpenOnes(t *testing.T) {
	m, f := keptModel(t, i18n.English, wideWidth, 40, keptFile())
	screen := flat(m.render())
	for _, want := range []string{"kept by office, open for lab", "kept by office, lab", "keep keys"} {
		if !strings.Contains(screen, want) {
			t.Fatalf("the page lacks %q:\n%s", want, screen)
		}
	}
	send(m, "v")
	if m.modal == nil || !strings.Contains(flat(m.render()), "backup-keys keep-all") {
		t.Fatalf("no question with the command:\n%s", m.render())
	}
	f.report = strings.Replace(appliedReport(hostchange.ActionBackupKeepKeys), `"warning":""`, `"warning":"the key of the target disk cannot be kept"`, 1)
	send(m, "y")
	if !slices.Contains(f.reqs[len(f.reqs)-1].Args, hostchange.ActionBackupKeepKeys) {
		t.Fatalf("request %+v", f.reqs[len(f.reqs)-1])
	}
	if screen := flat(m.render()); !strings.Contains(screen, "Warning: the key of the target disk cannot be kept") {
		t.Fatalf("the warning of the report is not shown:\n%s", screen)
	}
}

func TestBackupTargetsWithEveryKeyKeptOfferNothing(t *testing.T) {
	kept := keptFile()
	kept.Targets["disk"][demoRecipientLab] = "sealed-example"
	m, _ := keptModel(t, i18n.English, wideWidth, 40, kept)
	if screen := flat(m.render()); strings.Contains(screen, "keep keys") || strings.Contains(screen, "open for") {
		t.Fatalf("the page offers to keep keys that are kept:\n%s", screen)
	}
	send(m, "v")
	if m.modal != nil {
		t.Fatalf("a question without an open key:\n%s", m.render())
	}
}

func TestBackupTargetsWithoutAStationThatKeepsSaySo(t *testing.T) {
	m, _ := keptModel(t, i18n.German, wideWidth, 40, backuptarget.KeptKeys{})
	m.hostStations = &fakeStations{list: control.StationListResult{Stations: []control.StationInfo{{ID: "guest", Role: control.StationRoleRead}}}}
	send(m, "R")
	if screen := flat(m.render()); !strings.Contains(screen, "keine Leitstelle verwahrt ihn") {
		t.Fatalf("no statement:\n%s", screen)
	}
}

func TestStationInviteKeepsTheBackupKeysUnlessTheFormSaysNo(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	f.report = inviteReport(demoPairToken(t, testNow.Add(time.Hour)))
	toStationsPage(t, m, demoStations())
	send(m, seq(keys("n"), typed("camp"), keys("ctrl+s"))...)
	if screen := flat(m.render()); !strings.Contains(screen, "--keep-backup-keys=true") || !strings.Contains(screen, "keep the keys of the backups of this host") {
		t.Fatalf("the question does not name the default:\n%s", screen)
	}
	send(m, "n")
	send(m, seq(keys("n"), typed("camp"), keys("down", "down", "down", "down", "down", "pick:next", "ctrl+s"))...)
	if screen := flat(m.render()); !strings.Contains(screen, "--keep-backup-keys=false") || !strings.Contains(screen, "keeps no key of the backups") {
		t.Fatalf("the question does not name the choice:\n%s", screen)
	}
}

func TestStationPairedNamesWhetherTheKeysAreKept(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	f.report = strings.Replace(pairedReport, `}`, `,"keeps_backup_keys":true}`, 1)
	toStationsPage(t, m, demoStations())
	send(m, "p")
	paste(m, demoPairToken(t, testNow.Add(time.Hour)))
	send(m, "ctrl+s", "y")
	if screen := flat(m.render()); !strings.Contains(screen, "keeps the backup keys of the other host") {
		t.Fatalf("the result does not say it:\n%s", screen)
	}
}

// keysHost is a coupled host whose backup keys this station keeps: one target kept, one still open.
func keysHost() *fakeHosts {
	h := demoHosts()
	at := time.Date(2026, 11, 20, 8, 0, 0, 0, time.UTC)
	h.res.Hosts[0].BackupKeys = control.HostReading[control.HostBackupKeys]{Available: true, Value: control.HostBackupKeys{Kept: true,
		Targets: []control.HostBackupKey{{Target: "disk", KeptAt: &at}, {Target: "offsite"}}}}
	return h
}

func TestControlHostViewShowsWhichBackupKeysAreKept(t *testing.T) {
	m := controlModel(t, i18n.English, keysHost(), wideWidth, 60)
	send(m, "enter")
	screen := flat(m.render())
	for _, want := range []string{"Backup keys", "kept since 2026-11-20", "open", "keep-keys"} {
		if !strings.Contains(screen, want) {
			t.Fatalf("the view lacks %q:\n%s", want, screen)
		}
	}
	send(m, "esc", "down", "enter")
	if screen := flat(m.render()); !strings.Contains(screen, "The host has not answered, so its targets") || strings.Contains(screen, "older version") {
		t.Fatalf("a host that does not answer does not say that the kept keys stay:\n%s", screen)
	}
}

func TestControlHostViewSaysWhyNoBackupKeyIsKept(t *testing.T) {
	for want, reading := range map[string]control.HostReading[control.HostBackupKeys]{
		"paired without keeping": {Available: true},
		"older version":          {},
	} {
		h := demoHosts()
		h.res.Hosts[0].BackupKeys = reading
		m := controlModel(t, i18n.English, h, wideWidth, 60)
		send(m, "enter")
		if screen := flat(m.render()); !strings.Contains(screen, want) {
			t.Fatalf("the view lacks %q:\n%s", want, screen)
		}
	}
}

func TestControlShowKeysRunsThroughSudoAndForgetsTheKeys(t *testing.T) {
	key := randomSecret(t)
	m := controlModel(t, i18n.English, keysHost(), wideWidth, 60)
	m.euid = func() int { return 1000 }
	f := &fakeRoot{report: `[{"host":"web.example.org","target":"disk","key":"` + key + `","kept_at":"2026-11-20T08:00:00Z","coupled":true,"host_key_fingerprint":"SHA256:demo"}]`}
	m.root = f.hook()
	send(m, "enter", "s")
	if m.modal == nil || !strings.Contains(m.render(), "sudo qhost control backup-keys --output json") || !strings.Contains(m.render(), "--host=web.example.org") {
		t.Fatalf("no question with the command:\n%s", m.render())
	}
	send(m, "y")
	if !slices.Equal(f.lastArgs(t), []string{"backup-keys", "--output", "json", "--host=web.example.org"}) {
		t.Fatalf("arguments %q", f.lastArgs(t))
	}
	if screen := m.render(); !strings.Contains(screen, key) || strings.Contains(toldFailure(m)+toldNotice(m)+toldResult(m), key) {
		t.Fatalf("the key is not shown, or it reached a message line:\n%s", screen)
	}
	send(m, "esc")
	if m.modal != nil || strings.Contains(m.render(), key) {
		t.Fatalf("the key stays after the message closed:\n%s", m.render())
	}
}

func TestGoldenBackupTargetsKept(t *testing.T) {
	for name, lang := range goldenLangs {
		for size, dim := range goldenFormSizes {
			t.Run(name+"."+size, func(t *testing.T) {
				m, _ := keptModel(t, lang, dim[0], dim[1], keptFile())
				screen := m.render()
				checkScreen(t, screen, dim[0], dim[1])
				checkGolden(t, "backups.targets.kept."+name+"."+size+".golden", screen+"\n")
			})
		}
	}
}

func TestGoldenControlHostBackupKeys(t *testing.T) {
	goldenControl(t, "control.host.backupkeys", 60, keysHost, "enter", "end")
}
