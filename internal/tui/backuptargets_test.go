package tui

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// placeholderBackupKey is the invented key the goldens show; it is no key of any repository.
const placeholderBackupKey = "example-only-not-a-real-key-abcd"

// testBackupTargets are two invented targets: a folder and an SFTP server with a password.
func testBackupTargets(t *testing.T) backuptarget.State {
	t.Helper()
	local, err := backuptarget.ParseArgs("local", []string{"path=/mnt/backup/restic"})
	if err != nil {
		t.Fatal(err)
	}
	box, err := backuptarget.ParseArgs("sftp", []string{"auth=password", "host=192.0.2.10", "port=23", "user=u100", "path=restic"})
	if err != nil {
		t.Fatal(err)
	}
	return backuptarget.NewState().With("disk", &local).With("offsite", &box)
}

// randomSecret is a secret of the test run, made anew each time.
func randomSecret(t *testing.T) string {
	t.Helper()
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return "test-" + hex.EncodeToString(b)
}

// backupModel is the interface on the Backups area, run as the user ada without root, with the targets st and the key
// the forms make set to key.
func backupModel(t *testing.T, lang i18n.Lang, width, rows int, st backuptarget.State, key string) (*Model, *fakeRoot) {
	t.Helper()
	old := newBackupKey
	newBackupKey = func() (string, error) { return key, nil }
	t.Cleanup(func() { newBackupKey = old })
	m := newTestModel(t, lang, demoBackend(), width, rows)
	m.euid = func() int { return 1000 }
	f := &fakeRoot{report: appliedReport(hostchange.ActionBackupAddTarget)}
	m.root = f.hook()
	m.bk.src = func() (backuptarget.State, error) { return st, nil }
	send(m, "go:backups")
	return m, f
}

func TestBackupsStandBetweenSecurityAndNetwork(t *testing.T) {
	m, _ := backupModel(t, i18n.English, wideWidth, 40, backuptarget.NewState(), placeholderBackupKey)
	ids := areaIDs(m)
	if i := slices.Index(ids, areaBackups); i < 1 || ids[i-1] != areaSecurity {
		t.Fatalf("areas %v, want Backups right after Security", ids)
	}
	if screen := flat(m.render()); !strings.Contains(screen, "No target yet") || !strings.Contains(screen, "add target") {
		t.Fatalf("the empty area lacks its sentence or key:\n%s", screen)
	}
}

func TestBackupTargetListShowsNoSecretAndOffersTheActions(t *testing.T) {
	m, _ := backupModel(t, i18n.English, wideWidth, 40, testBackupTargets(t), placeholderBackupKey)
	screen := shown(m)
	for _, want := range []string{"disk folder restic /mnt/backup/restic none", "offsite SFTP restic sftp:u100@192.0.2.10:restic password",
		"check", "show key", "remove"} {
		if !strings.Contains(screen, want) {
			t.Errorf("the list lacks %q:\n%s", want, screen)
		}
	}
}

func TestBackupTargetSetupShowsTheKeyOnceAndNeedsItsLastGroup(t *testing.T) {
	key, err := backuptarget.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	m, f := backupModel(t, i18n.English, wideWidth, 40, backuptarget.NewState(), key)
	send(m, seq(keys("n"), typed("usb"), keys("ctrl+s"), typed("/mnt/usb/restic"), keys("ctrl+s"))...)
	if screen := m.render(); !strings.Contains(screen, key) || !strings.Contains(flat(screen), "Save this key now") {
		t.Fatalf("the key form does not show the key:\n%s", screen)
	}
	send(m, seq(typed("zzzz"), keys("ctrl+s"))...)
	if m.modal != nil || !strings.Contains(flat(m.render()), "This is not the last group of the key") {
		t.Fatalf("a wrong group went on:\n%s", m.render())
	}
	for range 4 {
		send(m, "backspace")
	}
	send(m, seq(typed(backuptarget.ConfirmPart(key)), keys("ctrl+s"))...)
	if m.modal == nil || m.set.form != nil {
		t.Fatalf("no question, or the key form stays open:\n%s", m.render())
	}
	screen := m.render()
	if strings.Contains(screen, key) || !strings.Contains(flat(screen), "systemd-creds encrypt") {
		t.Fatalf("the question shows the key or lacks the commands:\n%s", screen)
	}
	send(m, "y")
	checkBackupAddRun(t, m, f, key)
}

// checkBackupAddRun checks the run of the set-up of usb: its arguments, the confirmed key on standard input only, the
// input overwritten afterwards and a result without the key.
func checkBackupAddRun(t *testing.T, m *Model, f *fakeRoot, key string) {
	t.Helper()
	want := []string{"-n", "qhost-fake", "host", "apply", "--confirm", "--output", "json", "--", hostchange.ActionBackupAddTarget, "usb", "local",
		"path=/mnt/usb/restic"}
	if len(f.bgs) != 1 || !slices.Equal(f.bgs[0].Args[1:], want) {
		t.Fatalf("runs %v, want one with %q", f.bgs, want)
	}
	in, err := backuptarget.ParseInput(f.stdins[0])
	if err != nil || in.Key != key {
		t.Fatalf("the standard input does not carry the confirmed key: %v", err)
	}
	for _, req := range f.reqs {
		if len(req.Secret) > 0 && bytes.ContainsFunc(req.Secret, func(r rune) bool { return r != 0 }) {
			t.Fatal("the input was not overwritten after the run")
		}
	}
	if screen := m.render(); strings.Contains(screen, key) || !strings.Contains(flat(screen), "Done: Set up the backup target usb") {
		t.Fatalf("the result shows the key or lacks the result:\n%s", screen)
	}
}

func TestBackupTargetKeyGoesWithItsForm(t *testing.T) {
	key := placeholderBackupKey
	m, f := backupModel(t, i18n.English, wideWidth, 40, backuptarget.NewState(), key)
	send(m, seq(keys("n"), typed("usb"), keys("ctrl+s"), typed("/mnt/usb/restic"), keys("ctrl+s"), keys("esc"))...)
	if m.set.form != nil || m.modal != nil || strings.Contains(m.render(), key) || len(f.reqs) != 0 {
		t.Fatalf("the key outlived its form, or something ran:\n%s", m.render())
	}
}

func TestBackupTargetWithBorgCarriesItsToolAndShowsItInTheList(t *testing.T) {
	st := testBackupTargets(t)
	borg, err := backuptarget.ParseArgs("local", []string{"path=/mnt/backup/borg", "tool=borg"})
	if err != nil {
		t.Fatal(err)
	}
	m, f := backupModel(t, i18n.English, wideWidth, 40, st.With("vault", &borg), placeholderBackupKey)
	if screen := flat(m.render()); !strings.Contains(screen, "vault folder borg /mnt/backup/borg none") {
		t.Fatalf("the list lacks the borg target:\n%s", screen)
	}
	send(m, seq(keys("n"), typed("usb"), keys("down", "down", "pick:next", "ctrl+s"), typed("/mnt/usb/restic"), keys("ctrl+s"))...)
	send(m, seq(typed(backuptarget.ConfirmPart(placeholderBackupKey)), keys("ctrl+s"))...)
	send(m, "y")
	want := []string{"usb", "local", "path=/mnt/usb/restic", "tool=borg"}
	if len(f.bgs) != 1 || !slices.Equal(f.bgs[0].Args[len(f.bgs[0].Args)-len(want):], want) {
		t.Fatalf("runs %v, want the arguments %q", f.bgs, want)
	}
}

func TestBackupTargetRefusesBorgForS3AndRESTServers(t *testing.T) {
	m, f := backupModel(t, i18n.English, wideWidth, 40, backuptarget.NewState(), placeholderBackupKey)
	send(m, seq(keys("n"), typed("cloud"), keys("down", "pick:next", "pick:next", "pick:next", "down", "pick:next", "ctrl+s"))...)
	if m.set.form == nil || m.set.form.kind != formBackupTarget || !strings.Contains(flat(m.render()), "borg cannot keep a repository") || len(f.reqs) != 0 {
		t.Fatalf("borg on S3 was not refused:\n%s", m.render())
	}
}

func TestBackupTargetSFTPPasswordStaysMasked(t *testing.T) {
	password := randomSecret(t)
	m, f := backupModel(t, i18n.English, wideWidth, 40, backuptarget.NewState(), placeholderBackupKey)
	send(m, seq(keys("n"), typed("box"), keys("down", "pick:next", "pick:next", "ctrl+s"), typed("192.0.2.10"), keys("down", "down"),
		typed("u100"), keys("down"), typed("restic"), keys("down"), typed(password))...)
	noLeak(t, m.render(), password)
	send(m, "ctrl+s")
	send(m, seq(typed(backuptarget.ConfirmPart(placeholderBackupKey)), keys("ctrl+s"))...)
	noLeak(t, m.render(), password)
	send(m, "y")
	if len(f.stdins) != 1 {
		t.Fatalf("runs %d:\n%s", len(f.stdins), m.render())
	}
	var in backuptarget.Input
	if err := json.Unmarshal(f.stdins[0], &in); err != nil || in.Access.Password != password {
		t.Fatalf("the standard input does not carry the password: %v", err)
	}
	if args := f.bgs[0].Args; !slices.Contains(args, "auth=password") || slices.ContainsFunc(args, func(a string) bool { return strings.Contains(a, password) }) {
		t.Fatalf("arguments %q", args)
	}
	noLeak(t, m.render(), password)
}

func TestBackupTargetAccessFormRefusesWhatTheActionWould(t *testing.T) {
	m, _ := backupModel(t, i18n.English, wideWidth, 40, testBackupTargets(t), placeholderBackupKey)
	send(m, seq(keys("n"), typed("disk"), keys("ctrl+s"))...)
	if !strings.Contains(flat(m.render()), "There is a target with this name already.") {
		t.Fatalf("a taken name went on:\n%s", m.render())
	}
	send(m, seq(keys("backspace", "backspace", "backspace", "backspace"), typed("rel"), keys("ctrl+s"), typed("relative/path"), keys("ctrl+s"))...)
	if screen := flat(m.render()); m.set.form == nil || m.set.form.kind != formBackupAccess || !strings.Contains(screen, "clean absolute folder") {
		t.Fatalf("a relative folder went on:\n%s", screen)
	}
}

func TestBackupTargetShowKeyRunsThroughSudoAndForgetsTheKey(t *testing.T) {
	key := randomSecret(t)
	m, f := backupModel(t, i18n.English, wideWidth, 40, testBackupTargets(t), placeholderBackupKey)
	f.report = `{"journal_id":"j1","action":"backup.show-key","result":"applied","key":"` + key + `"}`
	send(m, "s")
	if m.modal == nil || !strings.Contains(flat(m.render()), "sudo qhost backup target show-key --confirm --output json -- disk") {
		t.Fatalf("no question with the command:\n%s", m.render())
	}
	send(m, "y")
	if !slices.Equal(f.lastArgs(t), []string{"target", "show-key", "--confirm", "--output", "json", "--", "disk"}) {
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

func TestBackupTargetCheckShowsWhatTheCheckReported(t *testing.T) {
	m, f := backupModel(t, i18n.English, wideWidth, 40, testBackupTargets(t), placeholderBackupKey)
	r := hostchange.NewRegistry()
	if err := r.Register(hostchange.Definition{ID: hostchange.ActionBackupCheckTarget, Plan: func([]string, []byte) (hostchange.Plan, error) {
		return hostchange.Plan{Sentence: "check", Commands: []hostchange.Command{{Argv: []string{"df", "-h", "/mnt/backup/restic"}}},
			Live: true, NotReversible: "it only reads"}, nil
	}}); err != nil {
		t.Fatal(err)
	}
	m.hostReg = r
	f.report = appliedReport(hostchange.ActionBackupCheckTarget)
	f.stderr = "Size Used Avail Mounted on\n 916G 210G 660G /mnt/backup\n"
	send(m, "t")
	if m.modal == nil || !strings.Contains(flat(m.render()), "Check the backup target disk") {
		t.Fatalf("no question:\n%s", m.render())
	}
	send(m, "y")
	if req := f.reqs[len(f.reqs)-1]; !req.Live || !slices.Contains(req.Args, hostchange.ActionBackupCheckTarget) {
		t.Fatalf("request %+v", req)
	}
	if screen := flat(m.render()); !strings.Contains(screen, "916G 210G 660G /mnt/backup") {
		t.Fatalf("the result lacks the output of the check:\n%s", screen)
	}
}

func TestBackupTargetRemoveSaysTheRepositoryStays(t *testing.T) {
	m, f := backupModel(t, i18n.German, wideWidth, 40, testBackupTargets(t), placeholderBackupKey)
	f.report = appliedReport(hostchange.ActionBackupRemoveTarget)
	if !m.bk.list.Select(kittui.ItemID("offsite")) {
		t.Fatal("no row for offsite")
	}
	send(m, "d")
	if screen := flat(m.render()); m.modal == nil || !strings.Contains(screen, "Das Repository am Ziel bleibt mit seinen Backups erhalten") {
		t.Fatalf("the question lacks the repository:\n%s", screen)
	}
	send(m, "y")
	if args := f.lastArgs(t); !slices.Equal(args[len(args)-2:], []string{hostchange.ActionBackupRemoveTarget, "offsite"}) {
		t.Fatalf("arguments %q", args)
	}
}

func TestGoldenBackupTargets(t *testing.T) {
	for name, lang := range goldenLangs {
		for size, dim := range goldenFormSizes {
			t.Run(name+"."+size, func(t *testing.T) {
				m, _ := backupModel(t, lang, dim[0], dim[1], testBackupTargets(t), placeholderBackupKey)
				screen := m.render()
				checkScreen(t, screen, dim[0], dim[1])
				checkGolden(t, "backups.targets."+name+"."+size+".golden", screen+"\n")
			})
		}
	}
}

// The key form with the invented key in place of a real one.
func TestGoldenBackupTargetKeyForm(t *testing.T) {
	for name, lang := range goldenLangs {
		for size, dim := range goldenFormSizes {
			t.Run(name+"."+size, func(t *testing.T) {
				m, _ := backupModel(t, lang, dim[0], dim[1], backuptarget.NewState(), placeholderBackupKey)
				send(m, seq(keys("n"), typed("usb"), keys("ctrl+s"), typed("/mnt/usb/restic"), keys("ctrl+s"))...)
				screen := m.render()
				checkScreen(t, screen, dim[0], dim[1])
				checkGolden(t, "backups.key."+name+"."+size+".golden", screen+"\n")
			})
		}
	}
}
