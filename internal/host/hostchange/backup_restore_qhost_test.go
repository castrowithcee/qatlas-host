package hostchange

import (
	"context"
	"errors"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
)

// fakeQhost stands for the vault, the readers and the service of this host. The vault opens with the word "right".
type fakeQhost struct {
	key            []byte
	strict, silent bool
	badConfig      string
	moved          bool
	// answers says for each start whether the service answers; without an entry it does.
	answers []bool
}

const rightWord, wrongWord = "right-word", "wrong-word"

func (f *fakeQhost) OpenVault(_ string, in RestoreVaultInput) ([]byte, error) {
	if in.Passphrase != rightWord {
		return nil, errors.New("the passphrase is wrong")
	}
	if f.strict {
		return nil, nil
	}
	return []byte("new key"), nil
}
func (f *fakeQhost) CheckState(string) error { return nil }
func (f *fakeQhost) CheckConfig(_, p string) error {
	if p == f.badConfig {
		return errors.New("a format this version does not read")
	}
	return nil
}
func (f *fakeQhost) MachineKey() ([]byte, error) { return f.key, nil }
func (f *fakeQhost) SetMachineKey(_ context.Context, key []byte) error {
	f.key = key
	return nil
}
func (f *fakeQhost) MoveTimers(context.Context) error { f.moved = true; return nil }
func (f *fakeQhost) Answers(context.Context) error {
	if len(f.answers) == 0 {
		return nil
	}
	ok := f.answers[0]
	f.answers = f.answers[1:]
	if !ok {
		return errors.New("no answer")
	}
	return nil
}

type qhostWorld struct {
	*servicesWorld
	fake   *fakeQhost
	runner *Runner
	live   strings.Builder
}

const qhostSnapshot = "0123abcd"

func newQhostWorld(t *testing.T) *qhostWorld {
	t.Helper()
	w := &qhostWorld{fake: &fakeQhost{key: []byte("old key")}}
	w.servicesWorld = newServicesWorld(t, map[string]string{
		"/var/lib/qhost/notify-channels.json":            "old channels",
		"/var/lib/qhost/vault/document":                  "old vault",
		"/var/lib/qhost/profile-source/known_hosts":      "old hosts",
		"/var/lib/qhost/profile-source/repo/.git/config": "[core]\nfsmonitor=evil",
		"/var/lib/qhost/notify-logos/evil->":             "/etc/shadow",
		"/var/lib/qhost/security.db":                     "old baseline",
		"/var/lib/qhost-host/journal/0001.json":          "{}",
		"/var/cache/qhost-backup/host/metrics.db":        "old history",
		"/etc/qhost/schedule.json":                       "old schedule",
		"/etc/qhost/areas.json":                          "same",
		"/etc/qhost/backup.json":                         "old targets",
		"/etc/qhost/strange.json":                        "x",
		"/etc/qhost-deploy/display-name.json":            "old name",
	})
	for p, content := range map[string]string{"notify-channels.json": "new channels", "vault/document": "new vault", "security.db": "new baseline", "metrics.db": "new history",
		"metrics.db-wal": "new wal"} {
		w.write(t, "/var/lib/qhost/"+p, content)
	}
	w.write(t, "/etc/qhost/schedule.json", "new schedule")
	w.write(t, "/etc/qhost/areas.json", "same")
	w.write(t, "/etc/qhost/backup.json", "new targets")
	oldRestorer, oldAccount := qhostRestorer, restoreQhostAccount
	t.Cleanup(func() { qhostRestorer, restoreQhostAccount = oldRestorer, oldAccount })
	SetQhostRestore(w.fake)
	restoreQhostAccount = func() (hostadmin.Account, error) {
		return hostadmin.Account{UID: os.Getuid(), GID: os.Getgid()}, nil
	}
	j, err := OpenJournal(filepath.Join(t.TempDir(), "host", "journal"), os.Getuid())
	if err != nil {
		t.Fatal(err)
	}
	w.runner = &Runner{Registry: Default(), Journal: j, Exec: SystemExecutor{}, Now: time.Now, Live: &w.live}
	return w
}

func (w *qhostWorld) apply(t *testing.T, word string, entries ...string) (Entry, map[string]RestoreOutcome) {
	t.Helper()
	w.live.Reset()
	w.ran = nil
	res, err := w.runner.Apply(context.Background(), ActionBackupRestoreQhost, append([]string{"disk", qhostSnapshot}, entries...), []byte(`{"passphrase":"`+word+`"}`))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]RestoreOutcome{}
	for _, o := range ParseRestoreOutcomes([]byte(w.live.String())) {
		got[o.ID] = o
	}
	return res.Entry, got
}

// files checks the content of files of this server; an empty one must not exist.
func (w *qhostWorld) files(t *testing.T, want map[string]string) {
	t.Helper()
	for p, content := range want {
		if data, _ := hostFile(p); string(data) != content {
			t.Errorf("%s holds %q, want %q", p, data, content)
		}
	}
}

var previousQhost = map[string]string{
	"/var/lib/qhost/notify-channels.json": "new channels", "/var/lib/qhost/vault/document": "new vault", "/var/lib/qhost/security.db": "new baseline",
	"/var/lib/qhost/metrics.db": "new history", "/etc/qhost/schedule.json": "new schedule", "/etc/qhost/backup.json": "new targets",
}

var allQhostEntries = []string{RestoreQhostState, RestoreQhostVault, RestoreQhostMetrics, RestoreQhostJournal, "/etc/qhost/schedule.json", "/etc/qhost/areas.json"}

func TestRestoreQhostTakesTheOldStateAndKeepsTheOneHere(t *testing.T) {
	w := newQhostWorld(t)
	entry, got := w.apply(t, rightWord, allQhostEntries...)
	if entry.Result != ResultApplied {
		t.Fatalf("%+v", entry)
	}
	for id, want := range map[string]string{RestoreQhostState: RestoreApplied, RestoreQhostVault: RestoreApplied, RestoreQhostMetrics: RestoreApplied,
		RestoreQhostJournal: RestoreApplied, "/etc/qhost/schedule.json": RestoreApplied, "/etc/qhost/areas.json": RestorePresent} {
		if got[id].Status != want {
			t.Errorf("%s: %+v, want %s", id, got[id], want)
		}
	}
	kept := path.Join(replacedDir, qhostSnapshot)
	w.files(t, map[string]string{
		"/var/lib/qhost/notify-channels.json": "old channels", "/var/lib/qhost/vault/document": "old vault", "/var/lib/qhost/metrics.db": "old history",
		"/var/lib/qhost/profile-source/known_hosts": "old hosts", "/etc/qhost/schedule.json": "old schedule", "/etc/qhost/backup.json": "new targets",
		"/var/lib/qhost/security.db": "", "/var/lib/qhost/metrics.db-wal": "", "/var/lib/qhost/profile-source/repo/.git/config": "", "/var/lib/qhost/notify-logos/evil": "",
		kept + "/var/lib/qhost/notify-channels.json": "new channels", kept + "/var/lib/qhost/vault/document": "new vault",
		kept + "/var/lib/qhost/security.db": "new baseline", kept + "/var/lib/qhost/metrics.db-wal": "new wal", kept + "/etc/qhost/schedule.json": "new schedule",
		"/var/lib/qhost-host/journal/0001.json": "", path.Join(oldJournalDir, qhostSnapshot, "0001.json"): "{}",
	})
	if string(w.fake.key) != "new key" || !w.fake.moved {
		t.Errorf("machine key %q, timers moved %v", w.fake.key, w.fake.moved)
	}
	if fi, err := os.Stat(path.Join(w.root, "/var/lib/qhost/notify-channels.json")); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("%v %v", fi, err)
	}
	if line := strings.Join(w.ran, "; "); line != "systemctl stop qhost.service; systemctl start qhost.service" {
		t.Error(line)
	}
	if list, _ := w.runner.Journal.List(); len(list) != 1 || list[0].Reversible {
		t.Errorf("the journal holds %d entries", len(list))
	}
}

func TestRestoreQhostLeavesWhatChangedHereSinceInASecondRun(t *testing.T) {
	w := newQhostWorld(t)
	w.apply(t, rightWord, allQhostEntries...)
	kept := path.Join(replacedDir, qhostSnapshot)
	w.write(t, "/etc/qhost/schedule.json", "changed since")
	_, again := w.apply(t, rightWord, allQhostEntries...)
	for id, o := range again {
		if o.Status != RestorePresent {
			t.Errorf("a second run: %s %+v", id, o)
		}
	}
	w.files(t, map[string]string{"/etc/qhost/schedule.json": "changed since", kept + "/etc/qhost/schedule.json": "new schedule"})
	if len(again) != len(allQhostEntries) || len(w.ran) != 0 {
		t.Errorf("a second run: %d outcomes, ran %q", len(again), w.ran)
	}
	checks, err := CheckRestoreQhost(context.Background(), "disk", qhostSnapshot)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range checks {
		if c.Kind != ServiceGroupInfo && !c.Present && c.ID != "/etc/qhost-deploy/display-name.json" && c.ID != "/etc/qhost/areas.json" {
			t.Errorf("not named as here: %+v", c)
		}
	}
}

func TestRestoreQhostWithAWrongPassphraseChangesNothingAndCanRunAgain(t *testing.T) {
	w := newQhostWorld(t)
	entry, _ := w.apply(t, wrongWord, allQhostEntries...)
	if entry.Result != ResultFailed || !strings.Contains(entry.Error, "the passphrase is wrong; nothing was changed") || len(w.ran) != 0 {
		t.Errorf("%+v, ran %q", entry, w.ran)
	}
	w.files(t, previousQhost)
	if entry, _ = w.apply(t, rightWord, allQhostEntries...); entry.Result != ResultApplied {
		t.Errorf("%+v", entry)
	}
}

func TestRestoreQhostPutsThePreviousStateBackWhenItFails(t *testing.T) {
	for name, breakIt := range map[string]func(*qhostWorld){
		"the service does not answer": func(w *qhostWorld) { w.fake.answers = []bool{false, true} },
		"a file that cannot be placed": func(w *qhostWorld) {
			p := path.Join(w.root, "/etc/qhost/schedule.json")
			_ = errors.Join(os.Remove(p), os.Mkdir(p, 0o755))
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newQhostWorld(t)
			breakIt(w)
			entry, _ := w.apply(t, rightWord, allQhostEntries...)
			if entry.Result != ResultFailed || !strings.Contains(entry.Error, "the previous state is back and the host service runs with it") {
				t.Errorf("%+v", entry)
			}
			want := map[string]string{}
			for p, content := range previousQhost {
				if name == "the service does not answer" || p != "/etc/qhost/schedule.json" {
					want[p] = content
				}
			}
			w.files(t, want)
			if string(w.fake.key) != "old key" || w.ran[len(w.ran)-1] != "systemctl start qhost.service" {
				t.Errorf("key %q, ran %q", w.fake.key, w.ran)
			}
			if left, _ := filepath.Glob(path.Join(w.root, replacedDir, qhostSnapshot, takenDir, "*")); len(left) != 0 || lstatOK(path.Join(w.root, qhostNext)) {
				t.Errorf("marks left: %q", left)
			}
		})
	}
}

func TestRestoreQhostContinuesAnInterruptedRun(t *testing.T) {
	w := newQhostWorld(t)
	kept := path.Join(replacedDir, qhostSnapshot, "/var/lib/qhost/notify-channels.json")
	w.write(t, kept, "new channels")
	w.write(t, "/var/lib/qhost/notify-channels.json", "half of an earlier run")
	if entry, _ := w.apply(t, rightWord, allQhostEntries...); entry.Result != ResultApplied {
		t.Fatalf("%+v", entry)
	}
	w.files(t, map[string]string{kept: "new channels", "/var/lib/qhost/notify-channels.json": "old channels"})
}

func TestRestoreQhostKeepsTheVaultHereWhenTheOldOneIsLeftOut(t *testing.T) {
	w := newQhostWorld(t)
	if entry, _ := w.apply(t, rightWord, RestoreQhostState); entry.Result != ResultApplied {
		t.Fatalf("%+v", entry)
	}
	w.files(t, map[string]string{"/var/lib/qhost/vault/document": "new vault", "/var/lib/qhost/notify-channels.json": "old channels"})
	if string(w.fake.key) != "old key" {
		t.Errorf("key %q", w.fake.key)
	}
}

func TestRestoreQhostLeavesAStrictVaultStrictAndSkipsAnUnusableFile(t *testing.T) {
	w := newQhostWorld(t)
	w.fake.strict, w.fake.badConfig = true, "/etc/qhost/schedule.json"
	_, got := w.apply(t, rightWord, allQhostEntries...)
	if w.fake.key != nil || !strings.Contains(got[RestoreQhostVault].Reason, "until you open it") {
		t.Errorf("key %q, %+v", w.fake.key, got[RestoreQhostVault])
	}
	if o := got["/etc/qhost/schedule.json"]; o.Status != RestoreSkipped || !strings.Contains(o.Reason, "a format this version does not read") {
		t.Errorf("%+v", o)
	}
	w.files(t, map[string]string{"/etc/qhost/schedule.json": "new schedule"})
}

// The word that opens the vault is in no text a person or the journal gets.
func TestRestoreQhostNeverShowsTheSecret(t *testing.T) {
	w := newQhostWorld(t)
	for _, word := range []string{wrongWord, rightWord} {
		plan, err := planBackupRestoreQhost(append([]string{"disk", qhostSnapshot}, allQhostEntries...), []byte(`{"recovery_key":"`+word+`"}`))
		if err != nil {
			t.Fatal(err)
		}
		entry, _ := w.apply(t, word, allQhostEntries...)
		file, err := os.ReadFile(filepath.Join(w.runner.Journal.dir, entry.ID+".json"))
		if err != nil {
			t.Fatal(err)
		}
		for what, text := range map[string]string{"plan": plan.Sentence + strings.Join(displays(plan.Commands), " ") + plan.NotReversible, "journal": string(file),
			"error": entry.Error, "output": w.live.String()} {
			if strings.Contains(text, word) {
				t.Errorf("the %s holds the secret: %s", what, text)
			}
		}
	}
	for _, bad := range []string{"", "{}", `{"passphrase":"a","recovery_key":"b"}`, `{"word":"` + wrongWord + `"}`} {
		if _, err := planBackupRestoreQhost([]string{"disk", qhostSnapshot, RestoreQhostState, RestoreQhostVault}, []byte(bad)); err == nil || strings.Contains(err.Error(), wrongWord) {
			t.Errorf("%q: %v", bad, err)
		}
	}
}

func TestCheckRestoreQhostNamesWhatItReplacesAndWhatStaysOut(t *testing.T) {
	newQhostWorld(t)
	checks, err := CheckRestoreQhost(context.Background(), "disk", qhostSnapshot)
	if err != nil {
		t.Fatal(err)
	}
	text := map[string]string{}
	for _, c := range checks {
		text[c.ID] = strings.Join(c.Notes, " ") + c.Problem
	}
	for id, want := range map[string]string{
		RestoreQhostState:                     "REPLACES what this server has: notify-channels.json, vault",
		"never-taken-over":                    "/etc/qhost/backup.json (the targets connected to this server stay), security.db",
		"not-covered":                         "/etc/qhost/strange.json",
		"control-station":                     "/var/lib/qhost-control",
		"/etc/qhost-deploy/display-name.json": "stays unless",
	} {
		if !strings.Contains(text[id], want) {
			t.Errorf("%s: %q does not say %q", id, text[id], want)
		}
	}
	for _, bad := range []string{"/etc/qhost/recipes.json", "/etc/qhost/vpn.json", "/etc/qhost/backup.json", "/var/lib/qhost/security.db", "/etc/shadow", VaultDropIn} {
		if _, err := restoreQhostEntries([]string{bad}); err == nil {
			t.Errorf("%s was taken as an entry", bad)
		}
	}
}
