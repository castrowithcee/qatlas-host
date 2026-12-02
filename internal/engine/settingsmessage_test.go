package engine

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

const messageBefore = `version: 1
update:
  mode: manual
  ceiling: minor
  observe: 60
backup:
  paths: [data]
  command: [sh, -c, dump-marker-old]
check:
  http:
    url: http://probe-marker-old.example/health
`

func TestSettingsMessageNamesChoicesAndNumbersWithValuesAndFreeValuesOnly(t *testing.T) {
	after := `version: 1
update:
  mode: automatic
  ceiling: major
  observe: 30
backup:
  paths: [data, more]
  command: [sh, -c, dump-marker-new]
  retention: {keep: 3}
check:
  containers: false
  http:
    url: http://probe-marker-new.example/health
promote:
  compare_images: true
`
	got := settingsMessage("web", []byte(messageBefore), rulesOf(t, after))
	want := "qhost: settings of web: update.mode manual -> automatic, update.ceiling minor -> major, " +
		"update.observe 60 -> 30, backup.paths changed, backup.command changed and 4 more"
	if got != want {
		t.Fatalf("message =\n%q\nwant\n%q", got, want)
	}
	before, _ := stacks.ParseSettings([]byte(messageBefore))
	all := strings.Join(settingsChanges("", reflect.ValueOf(before.Settings()), reflect.ValueOf(rulesOf(t, after).Settings())), ", ")
	if rest := "backup.command changed, backup.retention.keep 7 -> 3, check.containers true -> false, check.http.url changed, promote added"; !strings.HasSuffix(all, rest) {
		t.Fatalf("changes = %q", all)
	}
	if strings.Contains(got, "marker") || strings.ContainsAny(got, "\n\r") {
		t.Fatalf("message shows a free value or has more than one line: %q", got)
	}

	// Without the cut the rest is the free address and the added section.
	if got := settingsMessage("web", []byte(messageBefore), rulesOf(t, messageBefore+"promote:\n  compare_images: true\n")); got !=
		"qhost: settings of web: promote added" {
		t.Fatalf("added section = %q", got)
	}
	changedURL := strings.Replace(messageBefore, "probe-marker-old", "probe-marker-new", 1)
	if got := settingsMessage("web", []byte(messageBefore), rulesOf(t, changedURL)); got != "qhost: settings of web: check.http.url changed" {
		t.Fatalf("changed address = %q", got)
	}
}

func TestSettingsMessageForNewRemovedAndUnreadableSettings(t *testing.T) {
	if got := settingsMessage("web", nil, rulesOf(t, messageBefore)); got != "qhost: settings of web: update added, backup added, check added" {
		t.Fatalf("new settings = %q", got)
	}
	noBackup := "version: 1\nupdate:\n  mode: manual\n  ceiling: minor\ncheck:\n  http:\n    url: http://probe-marker-old.example/health\n"
	if got := settingsMessage("web", []byte(messageBefore), rulesOf(t, noBackup)); got != "qhost: settings of web: backup removed" {
		t.Fatalf("removed section = %q", got)
	}
	noHTTP := "version: 1\nupdate:\n  mode: manual\n  ceiling: minor\nbackup:\n  paths: [data]\n  command: [sh, -c, dump-marker-old]\n"
	if got := settingsMessage("web", []byte(messageBefore), rulesOf(t, noHTTP)); got != "qhost: settings of web: check.http removed" {
		t.Fatalf("removed check = %q", got)
	}
	// Another form with the same meaning names nothing; old content that cannot be read is not compared.
	if got := settingsMessage("web", []byte(messageBefore), rulesOf(t, messageBefore+"\n")); got != "qhost: settings of web" {
		t.Fatalf("same meaning = %q", got)
	}
	if got := settingsMessage("web", []byte("update: [broken\n"), rulesOf(t, messageBefore)); got != "qhost: settings of web" {
		t.Fatalf("unreadable before = %q", got)
	}
}

func TestSetSettingsCommitsTheChangedFields(t *testing.T) {
	r := newRig(t, "web", "db")
	r.deployAll()
	ctx := context.Background()
	if _, err := r.eng.SetSettings(ctx, "web", rulesOf(t, messageBefore)); err != nil {
		t.Fatal(err)
	}
	if _, err := r.eng.SetSettings(ctx, "web", rulesOf(t, strings.Replace(messageBefore, "mode: manual", "mode: automatic", 1))); err != nil {
		t.Fatal(err)
	}
	cs := r.copy.commits
	if len(cs) != 2 || cs[1].Message != "qhost: settings of web: update.mode manual -> automatic" {
		t.Fatalf("commits = %+v", cs)
	}
}

func TestSettingsMessageShowsTheWaitsOfTheHTTPCheck(t *testing.T) {
	const head = "version: 2\ncheck:\n  http:\n    url: http://probe.example/health\n"
	got := settingsMessage("web", []byte(head), rulesOf(t, head+"    ready_within: 8m\n    request_timeout: 20s\n"))
	want := "qhost: settings of web: check.http.ready_within 5m -> 8m, check.http.request_timeout 10s -> 20s. ready_within is how long a run waits after the start for the stack to be ready"
	if got != want {
		t.Fatalf("message = %q, want %q", got, want)
	}
}

func TestSettingsMessageNamesNoPurposeWithoutReadyWithin(t *testing.T) {
	const head = "version: 2\ncheck:\n  http:\n    url: http://probe.example/health\n"
	got := settingsMessage("web", []byte(head), rulesOf(t, head+"    request_timeout: 20s\n"))
	if want := "qhost: settings of web: check.http.request_timeout 10s -> 20s"; got != want {
		t.Fatalf("message = %q, want %q", got, want)
	}
}
