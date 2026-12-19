package notifier

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestHostChannelOfFormat5GetsTheBackupEventsOnUpdate(t *testing.T) {
	dir := t.TempDir()
	old := strings.Replace(oldAll, "]", `,"reboot-required","change-taken-back","oom-killed","service-failed","service-recovered",`+
		`"login-new-origin","login-root","login-failures","admin-added","ssh-key-added","port-opened"]`, 1)
	doc := strings.Replace(channelsDoc("5"), oldAll, old, 1)
	if err := os.WriteFile(filepath.Join(dir, HostSettingsFile), []byte(doc), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := OpenHostSettings(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := eventsOf(t, s, "all"); !slices.Equal(got, defaultEvents(HostEvents)) || !slices.Contains(got, EventBackupDone) {
		t.Fatalf("all = %v", got)
	}
	if got := eventsOf(t, s, "some"); !slices.Equal(got, []string{"failed", "ready"}) {
		t.Fatalf("some = %v", got)
	}
}

func TestBackupFailedGoesOutAtOnceAndBackupDoneIsCollected(t *testing.T) {
	for e, urgent := range map[string]bool{EventBackupFailed: true, EventBackupDone: false} {
		if slices.Contains(urgentEvents, e) != urgent || slices.Contains(AllEvents, e) || !slices.Contains(HostEvents, e) {
			t.Errorf("%s: urgent %v, instance %v, host %v", e, slices.Contains(urgentEvents, e), slices.Contains(AllEvents, e), slices.Contains(HostEvents, e))
		}
		if waits(Channel{Type: TypeSMTP}, e) == urgent {
			t.Errorf("%s: a mail channel waits %v", e, waits(Channel{Type: TypeSMTP}, e))
		}
	}
}

func TestBackupMessagesNameTargetStepSizeAndError(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	m := Message(Event{Type: EventBackupFailed, Time: at, Error: "repository is locked", Backup: &BackupInfo{Target: "disk", FailedStep: "backup"}})
	if m.Event != EventBackupFailed || m.Subject != "Host: backup failed" || !strings.Contains(m.Text, "target disk") || !strings.Contains(m.Text, "Failed step: backup") ||
		!strings.Contains(m.Text, "Error: repository is locked") || !strings.Contains(string(m.JSON), `"failed_step":"backup"`) {
		t.Fatalf("%+v %s", m, m.JSON)
	}
	m = Message(Event{Type: EventBackupDone, Time: at, Backup: &BackupInfo{Target: "disk", Seconds: 90, Bytes: 10240, Added: 2048}})
	if m.Subject != "Host: backup done" || !strings.Contains(m.Text, "Took: 1m30s") || !strings.Contains(m.Text, "new data: 2048 bytes") || strings.Contains(m.Text, "Error") {
		t.Fatalf("%+v", m)
	}
}

func TestBackupMessageOfARunWithFailedDumpsNamesThemAndWhatTheBackupDid(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	m := Message(Event{Type: EventBackupFailed, Time: at, Backup: &BackupInfo{Target: "disk", FailedStep: FailedStepDumps, DumpsFailed: []string{"shop/db", "blog/cache"}}})
	for _, want := range []string{"ran, but not every database was dumped", "No dump of: shop/db, blog/cache", "files of these databases as they are"} {
		if !strings.Contains(m.Text, want) {
			t.Errorf("the text lacks %q:\n%s", want, m.Text)
		}
	}
	if strings.Contains(m.Text, "Failed step") || !strings.Contains(string(m.JSON), `"dumps_failed":["shop/db","blog/cache"]`) {
		t.Fatalf("%s\n%s", m.Text, m.JSON)
	}
}

func TestHostChannelOfFormat8GetsBackupCheckFailedOnUpdate(t *testing.T) {
	dir := t.TempDir()
	prior := strings.Replace(oldAll, "]", `,"reboot-required","change-taken-back","oom-killed","service-failed","service-recovered",`+
		`"login-new-origin","login-root","login-failures","admin-added","ssh-key-added","port-opened","backup-failed","backup-done",`+
		`"resource-warning","resource-critical","resource-resolved","security-alert","security-finding"]`, 1)
	doc := strings.Replace(channelsDoc("8"), oldAll, prior, 1)
	if err := os.WriteFile(filepath.Join(dir, HostSettingsFile), []byte(doc), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := OpenHostSettings(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := eventsOf(t, s, "all"); !slices.Equal(got, defaultEvents(HostEvents)) || !slices.Contains(got, EventBackupCheckFailed) {
		t.Fatalf("all = %v", got)
	}
	if got := eventsOf(t, s, "some"); !slices.Equal(got, []string{"failed", "ready"}) {
		t.Fatalf("some = %v", got)
	}
}

func TestBackupCheckFailedGoesOutAtOnceAndNamesTargetStepAndError(t *testing.T) {
	if !slices.Contains(urgentEvents, EventBackupCheckFailed) || slices.Contains(AllEvents, EventBackupCheckFailed) || !slices.Contains(HostEvents, EventBackupCheckFailed) {
		t.Error("backup-check-failed is not an urgent event of the host only")
	}
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	m := Message(Event{Type: EventBackupCheckFailed, Time: at, Error: "pack is damaged", Backup: &BackupInfo{Target: "disk", FailedStep: "check"}})
	if m.Event != EventBackupCheckFailed || m.Subject != "Host: backup check failed" || !strings.Contains(m.Text, "target disk") || !strings.Contains(m.Text, "Failed step: check") ||
		!strings.Contains(m.Text, "Error: pack is damaged") || !strings.Contains(string(m.JSON), `"failed_step":"check"`) {
		t.Fatalf("%+v %s", m, m.JSON)
	}
}
