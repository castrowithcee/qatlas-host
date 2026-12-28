package notifier

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// A channel that was told of failed containers, which a stop outside qhost was until then, is told of the stop.
func TestInstanceChannelOfFormat9GetsStoppedOutsideOnUpdate(t *testing.T) {
	checkStoppedOutsideUpgrade(t, 9, settingsFile, OpenSettings)
}

func TestHostChannelOfFormat14GetsStoppedOutsideOnUpdate(t *testing.T) {
	checkStoppedOutsideUpgrade(t, 14, HostSettingsFile, OpenHostSettings)
}

func checkStoppedOutsideUpgrade(t *testing.T, schema int, file string, open func(string) (*Settings, error)) {
	t.Helper()
	dir := t.TempDir()
	report := ""
	if file == HostSettingsFile {
		report = `,"report":"off"`
	}
	if err := os.WriteFile(filepath.Join(dir, file), []byte(`{"schema":`+strconv.Itoa(schema)+`,"channels":[`+
		`{"name":"fail","type":"telegram","chat_id":"-1001","events":["container-failed"]`+report+`},`+
		`{"name":"some","type":"telegram","chat_id":"-1002","events":["failed"]`+report+`}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := eventsOf(t, s, "fail"); !slices.Equal(got, []string{EventContainerFailed, EventStoppedOutside, EventStacksHeld}) {
		t.Errorf("fail = %v", got)
	}
	if got := eventsOf(t, s, "some"); !slices.Equal(got, []string{EventFailed}) {
		t.Errorf("some = %v", got)
	}
}

func TestStoppedOutsideMessageNamesTheContainersAndTheWayBack(t *testing.T) {
	since := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	ev := Event{Type: EventStoppedOutside, Stack: "web", Stopped: []string{"web-app-1"}, Container: "web-app-1",
		WholeStack: true, Since: since, Time: since.Add(time.Minute)}
	m := Message(ev)
	for _, want := range []string{"web-app-1", "outside qhost", "2030-01-02T03:04:05Z", "start the stack in qhost"} {
		if !strings.Contains(m.Text, want) {
			t.Errorf("text has no %q: %s", want, m.Text)
		}
	}
	for _, want := range []string{`"stopped":["web-app-1"]`, `"whole_stack":true`, `"since":"2030-01-02T03:04:05Z"`} {
		if !strings.Contains(string(m.JSON), want) {
			t.Errorf("JSON has no %s: %s", want, m.JSON)
		}
	}
	ev.WholeStack = false
	if got := Message(ev).Subject; got != "Stack web: containers stopped outside qhost" {
		t.Errorf("subject %q", got)
	}
	if got := stateOf(ev); got != "stopped outside qhost" {
		t.Errorf("state %q", got)
	}
}

func TestHostChannelOfFormat15GetsBreakInSuspicionOnUpdate(t *testing.T) {
	dir := t.TempDir()
	all, err := json.Marshal(defaultEvents(slices.DeleteFunc(slices.Clone(HostEvents), func(e string) bool { return e == EventBreakInSuspicion })))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, HostSettingsFile), []byte(`{"schema":15,"channels":[`+
		`{"name":"all","type":"telegram","chat_id":"-1001","events":`+string(all)+`,"report":"off"},`+
		`{"name":"some","type":"telegram","chat_id":"-1002","events":["login-new-origin"],"report":"off"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := OpenHostSettings(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := eventsOf(t, s, "all"); !slices.Contains(got, EventBreakInSuspicion) {
		t.Errorf("all = %v", got)
	}
	if got := eventsOf(t, s, "some"); !slices.Equal(got, []string{EventLoginNewOrigin}) {
		t.Errorf("some = %v", got)
	}
}

func TestHostChannelOfFormat16GetsPersistenceEventsOnUpdate(t *testing.T) {
	dir := t.TempDir()
	all, err := json.Marshal(hostEventsWithout([]string{EventAutostartAdded, EventRootAccessAdded, EventProgramChanged, EventSystemFilesChanged, EventBreakInReaction}))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, HostSettingsFile), []byte(`{"schema":16,"channels":[`+
		`{"name":"all","type":"telegram","chat_id":"-1001","events":`+string(all)+`,"report":"off"},`+
		`{"name":"some","type":"telegram","chat_id":"-1002","events":["login-new-origin"],"report":"off"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := OpenHostSettings(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := eventsOf(t, s, "all"); !slices.Contains(got, EventAutostartAdded) || !slices.Contains(got, EventRootAccessAdded) {
		t.Errorf("all = %v", got)
	}
	if got := eventsOf(t, s, "some"); !slices.Equal(got, []string{EventLoginNewOrigin}) {
		t.Errorf("some = %v", got)
	}
}

func TestHostChannelOfFormat17GetsProgramChangedOnUpdate(t *testing.T) {
	dir := t.TempDir()
	all, err := json.Marshal(hostEventsWithout([]string{EventProgramChanged, EventSystemFilesChanged, EventBreakInReaction}))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, HostSettingsFile), []byte(`{"schema":17,"channels":[`+
		`{"name":"all","type":"telegram","chat_id":"-1001","events":`+string(all)+`,"report":"off"},`+
		`{"name":"some","type":"telegram","chat_id":"-1002","events":["login-new-origin"],"report":"off"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := OpenHostSettings(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := eventsOf(t, s, "all"); !slices.Contains(got, EventProgramChanged) {
		t.Errorf("all = %v", got)
	}
	if got := eventsOf(t, s, "some"); !slices.Equal(got, []string{EventLoginNewOrigin}) {
		t.Errorf("some = %v", got)
	}
}

func TestHostChannelOfFormat18GetsSystemFilesChangedOnUpdate(t *testing.T) {
	dir := t.TempDir()
	all, err := json.Marshal(hostEventsWithout([]string{EventSystemFilesChanged, EventBreakInReaction}))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, HostSettingsFile), []byte(`{"schema":18,"channels":[`+
		`{"name":"all","type":"telegram","chat_id":"-1001","events":`+string(all)+`,"report":"off"},`+
		`{"name":"some","type":"telegram","chat_id":"-1002","events":["login-new-origin"],"report":"off"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := OpenHostSettings(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := eventsOf(t, s, "all"); !slices.Contains(got, EventSystemFilesChanged) {
		t.Errorf("all = %v", got)
	}
	if got := eventsOf(t, s, "some"); !slices.Equal(got, []string{EventLoginNewOrigin}) {
		t.Errorf("some = %v", got)
	}
}

func TestHostChannelOfFormat19GetsBreakInReactionWithTheSuspicions(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, HostSettingsFile), []byte(`{"schema":19,"channels":[`+
		`{"name":"suspicions","type":"telegram","chat_id":"-1001","events":["break-in-suspicion"],"report":"off"},`+
		`{"name":"some","type":"telegram","chat_id":"-1002","events":["login-new-origin"],"report":"off"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := OpenHostSettings(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := eventsOf(t, s, "suspicions"); !slices.Equal(got, []string{EventBreakInSuspicion, EventBreakInReaction}) {
		t.Errorf("suspicions = %v", got)
	}
	if got := eventsOf(t, s, "some"); !slices.Equal(got, []string{EventLoginNewOrigin}) {
		t.Errorf("some = %v", got)
	}
}
