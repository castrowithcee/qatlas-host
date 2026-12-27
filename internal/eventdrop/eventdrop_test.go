package eventdrop

import (
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/formatnum/formatnumtest"
	"github.com/castrowithcee/qatlas-host/internal/nofollow"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

// readOnly returns the one event file in dir and its content; nothing else may be there.
func readOnly(t *testing.T, dir string) (string, []byte) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("drop folder = %v, %v", entries, err)
	}
	name := entries[0].Name()
	if strings.HasPrefix(name, TempPrefix) || !strings.HasSuffix(name, Suffix) {
		t.Fatalf("the file has the name %q", name)
	}
	info, err := os.Lstat(filepath.Join(dir, name))
	if err != nil || info.Mode() != fileMode {
		t.Fatalf("the file has the mode %v, %v", info.Mode(), err)
	}
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return name, data
}

func TestAWrittenEventIsReadBackRedactedAndWithoutTheFieldsOfTheDispatcher(t *testing.T) {
	dir := t.TempDir()
	secret := "invented-" + rand.Text()
	secrets := &redact.Redactor{}
	secrets.Add(secret)
	since := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	ev := notifier.Event{
		Type: notifier.EventRolledBack, Stack: "web", Run: "run-1", Commit: "0123456789abcdef", Error: "pull with " + secret + " failed",
		Items: []notifier.Item{{Variable: "APP_VERSION", Current: "1.0", Available: "1.1"}}, Kind: "exited", Container: "web-1",
		Since: since, Time: since.Add(time.Minute), Restarted: true, Attempts: 2, Cause: notifier.CauseObservation,
		Findings: []notifier.Finding{{Service: "app", State: "exited", ExitCode: 1, Lines: []string{"token " + secret},
			Probes: []notifier.Probe{{ExitCode: 1, Output: "refused " + secret}}}},
		FindingsMore: 3, DuringStack: "db", DuringRun: "run-0", SendLogs: true, Delivered: func(bool) {},
	}
	if err := Write(dir, ev, secrets); err != nil {
		t.Fatal(err)
	}
	name, data := readOnly(t, dir)
	if strings.Contains(string(data), secret) || strings.Contains(string(data), "send_logs") {
		t.Fatalf("the file holds what the instance would not send: %s", data)
	}
	got, err := Decode(name, data)
	if err != nil {
		t.Fatal(err)
	}
	want := ev
	want.SendLogs, want.Delivered = false, nil
	want.Error = "pull with " + redact.Marker + " failed"
	want.Findings = []notifier.Finding{{Service: "app", State: "exited", ExitCode: 1, Lines: []string{"token " + redact.Marker},
		Probes: []notifier.Probe{{ExitCode: 1, Output: "refused " + redact.Marker}}}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("read back\n%+v\nwant\n%+v", got, want)
	}
	if ev.Findings[0].Lines[0] == want.Findings[0].Lines[0] || ev.Findings[0].Probes[0].Output == want.Findings[0].Probes[0].Output {
		t.Fatal("the redaction changed the event of the caller")
	}
}

func TestEventsAreNamedInTheOrderTheyWereDropped(t *testing.T) {
	dir := t.TempDir()
	for _, stack := range []string{"first", "second"} {
		if err := Write(dir, notifier.Event{Type: notifier.EventSucceeded, Stack: stack}, nil); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 2 {
		t.Fatalf("drop folder = %v, %v", entries, err)
	}
	data, err := os.ReadFile(filepath.Join(dir, entries[0].Name()))
	if err != nil {
		t.Fatal(err)
	}
	if ev, err := Decode(entries[0].Name(), data); err != nil || ev.Stack != "first" {
		t.Fatalf("the first name holds %+v, %v", ev, err)
	}
}

func TestTheWriterFollowsNoLinkAndRefusesATooLargeEvent(t *testing.T) {
	base := t.TempDir()
	real := filepath.Join(base, "real")
	if err := os.Mkdir(real, 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(base, "link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	if err := Write(link, notifier.Event{Type: notifier.EventFailed}, nil); !errors.Is(err, nofollow.ErrLink) {
		t.Fatalf("a link as the drop folder: %v", err)
	}
	big := notifier.Event{Type: notifier.EventFailed, Error: strings.Repeat("x", MaxFileBytes)}
	if err := Write(real, big, nil); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("a too large event: %v", err)
	}
	if entries, _ := os.ReadDir(real); len(entries) != 0 {
		t.Fatalf("the refused events left %v", entries)
	}
}

func TestAnEventOfFormat1IsRead(t *testing.T) {
	ev, err := Decode("event.json", []byte(`{"schema":1,"type":"rolled-back","stack":"web","findings":[{"service":"app","state":"exited",`+
		`"exit_code":1,"oom_killed":false,"restarts":2,"log_lines":["last line"]}]}`))
	if err != nil || ev.Stack != "web" || len(ev.Findings) != 1 || ev.Findings[0].Lines[0] != "last line" || ev.Findings[0].Probes != nil {
		t.Fatalf("event = %+v, %v", ev, err)
	}
}

func TestAnEventOfFormat2IsRead(t *testing.T) {
	ev, err := Decode("event.json", []byte(`{"schema":2,"type":"container-failed","stack":"web","kind":"exited","container":"web-app-1"}`))
	if err != nil || ev.Type != notifier.EventContainerFailed || ev.Container != "web-app-1" || ev.Limit != nil {
		t.Fatalf("event = %+v, %v", ev, err)
	}
}

func TestAnEventOfFormat3IsRead(t *testing.T) {
	ev, err := Decode("event.json", []byte(`{"schema":3,"type":"resource-limit-near","stack":"web","container":"web-app-1","resource":"memory","limit":{"peak":9,"limit":10,"percent":90,"suggested":20,"compose":"mem_limit: 20"}}`))
	if err != nil || ev.Limit == nil || ev.Recurring != nil {
		t.Fatalf("event = %+v, %v", ev, err)
	}
}

func TestARecurringFailureEventKeepsItsFailures(t *testing.T) {
	dir := t.TempDir()
	in := notifier.Event{Type: notifier.EventRecurringFailure, Stack: "web", Container: "web-app-1",
		Recurring: &notifier.RecurringInfo{Usual: "03:00", Summary: true, More: 2, Failures: []notifier.RecurringTime{{At: "2030-01-02 03:00"}, {At: "2030-01-03 14:00", Other: true}}}}
	if err := Write(dir, in, nil); err != nil {
		t.Fatal(err)
	}
	name, data := readOnly(t, dir)
	out, err := Decode(name, data)
	if err != nil || !reflect.DeepEqual(out.Recurring, in.Recurring) || out.Container != in.Container {
		t.Fatalf("event = %+v, %v", out, err)
	}
}

func TestAProposalEventKeepsItsFormsAndAFileOfFormat4IsRead(t *testing.T) {
	dir := t.TempDir()
	in := notifier.NewProposalEvent(notifier.AreaDeploy, "stack-settings", "alice", "", "web", time.Date(2030, 1, 24, 12, 0, 0, 0, time.UTC))
	if err := Write(dir, in, nil); err != nil {
		t.Fatal(err)
	}
	name, data := readOnly(t, dir)
	out, err := Decode(name, data)
	if err != nil || out.Type != notifier.EventProposalSubmitted || out.Stack != "web" || !reflect.DeepEqual(out.Proposal, in.Proposal) {
		t.Fatalf("event = %+v, %v", out, err)
	}
	if ev, err := Decode("event.json", []byte(`{"schema":4,"type":"recurring-failure","stack":"web","container":"web-app-1"}`)); err != nil || ev.Container != "web-app-1" {
		t.Fatalf("event = %+v, %v", ev, err)
	}
}

func TestAStoppedOutsideEventKeepsItsContainersAndAFileOfFormat5IsRead(t *testing.T) {
	dir := t.TempDir()
	in := notifier.Event{Type: notifier.EventStoppedOutside, Stack: "web", Stopped: []string{"web-app-1", "db"}, WholeStack: true}
	if err := Write(dir, in, nil); err != nil {
		t.Fatal(err)
	}
	name, data := readOnly(t, dir)
	out, err := Decode(name, data)
	if err != nil || !out.WholeStack || !reflect.DeepEqual(out.Stopped, in.Stopped) {
		t.Fatalf("event = %+v, %v", out, err)
	}
	if ev, err := Decode("event.json", []byte(`{"schema":5,"type":"failed","stack":"web"}`)); err != nil || ev.Stack != "web" {
		t.Fatalf("event = %+v, %v", ev, err)
	}
}

func TestAResourceLimitNearEventKeepsItsResourceAndLimit(t *testing.T) {
	dir := t.TempDir()
	in := notifier.Event{Type: notifier.EventResourceLimitNear, Stack: "web", Container: "web-app-1", Resource: "memory",
		Limit: &notifier.LimitInfo{Peak: 900, Limit: 1000, Percent: 90, Suggested: 2000, Compose: "mem_limit: 2g"}}
	if err := Write(dir, in, nil); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("entries = %v, %v", entries, err)
	}
	data, err := os.ReadFile(filepath.Join(dir, entries[0].Name()))
	if err != nil {
		t.Fatal(err)
	}
	out, err := Decode(entries[0].Name(), data)
	if err != nil || out.Resource != "memory" || out.Limit == nil || *out.Limit != *in.Limit {
		t.Fatalf("event = %+v, %v", out, err)
	}
}

func TestAFileOfAnotherFormatIsRefused(t *testing.T) {
	for name, doc := range formatnumtest.Cases("schema", fileSchema, `"type":"failed"`) {
		t.Run(name, func(t *testing.T) {
			_, err := Decode("event.json", []byte(doc))
			formatnumtest.Refused(t, err, "event.json")
		})
	}
}

func TestAFileThatIsNotExactlyOneKnownEventIsRefused(t *testing.T) {
	for name, doc := range map[string]string{
		"unknown field":  `{"schema":1,"type":"failed","command":"invented"}`,
		"instance field": `{"schema":1,"type":"failed","instance":"example-bob"}`,
		"unknown type":   `{"schema":1,"type":"anything"}`,
		"no type":        `{"schema":1}`,
		"two documents":  `{"schema":1,"type":"failed"}{"schema":1,"type":"failed"}`,
		"no JSON object": `[1]`,
		"null":           `null`,
		"too large":      `{"schema":1,"type":"failed","error":"` + strings.Repeat("x", MaxFileBytes) + `"}`,
	} {
		t.Run(name, func(t *testing.T) {
			if ev, err := Decode("event.json", []byte(doc)); err == nil {
				t.Fatalf("accepted as %+v", ev)
			}
		})
	}
}

func TestOnlyUserNamesAndTheSystemNameAreInstances(t *testing.T) {
	for name, want := range map[string]bool{SystemInstance: true, "alice": true, "_svc-1": true, "": false, "..": false,
		"Alice": false, "a/b": false, ".hidden": false, strings.Repeat("a", 33): false} {
		if got := ValidInstance(name); got != want {
			t.Errorf("ValidInstance(%q) = %v", name, got)
		}
	}
	if got := Dir("/srv/example-drops", "alice"); got != "/srv/example-drops/alice" {
		t.Fatalf("Dir = %q", got)
	}
}
