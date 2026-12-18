package hostservice

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	kitnotify "github.com/castrowithcee/qatlas-kit/notify"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/admins"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/eventdrop"
	"github.com/castrowithcee/qatlas-host/internal/hostvault"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

// Invented instances: example-alice is the user running the test, so her files pass the owner check;
// example-mallory is another user, so a file of the test is foreign in her folder; example-ghost has no account.
const (
	aliceDrop   = "example-alice"
	malloryDrop = "example-mallory"
	ghostDrop   = "example-ghost"
)

// dropPasswd writes the passwd file of the invented instances and returns its path.
func dropPasswd(t *testing.T) string {
	t.Helper()
	uid := os.Getuid()
	path := filepath.Join(t.TempDir(), "passwd")
	users := fmt.Sprintf("root:x:0:0:root:/root:/bin/sh\n%s:x:%d:%d::/nonexistent:/usr/sbin/nologin\n%s:x:%d:%d::/nonexistent:/usr/sbin/nologin\n",
		aliceDrop, uid, uid, malloryDrop, uid+1, uid+1)
	if err := os.WriteFile(path, []byte(users), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// pickupEnv is a pickup over a fresh root whose events are recorded instead of sent.
type pickupEnv struct {
	root   string
	follow *notifier.FollowAllow
	p      *eventPickup
	logs   *lockedBuffer
	sent   []notifier.Event
	now    time.Time
}

func newPickupEnv(t *testing.T) *pickupEnv {
	t.Helper()
	e := &pickupEnv{root: filepath.Join(t.TempDir(), "drops"), logs: &lockedBuffer{}, now: time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)}
	follow, err := notifier.OpenFollowAllow(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// The invented instances may follow the host unless a test says otherwise.
	for _, u := range []string{aliceDrop, malloryDrop, ghostDrop} {
		if _, err := follow.Set(u, true); err != nil {
			t.Fatal(err)
		}
	}
	e.follow = follow
	e.p = &eventPickup{root: e.root, db: admins.Database{Passwd: dropPasswd(t)}, follow: follow,
		submit: func(ev notifier.Event) bool { e.sent = append(e.sent, ev); return true },
		now:    func() time.Time { return e.now }, log: slog.New(slog.NewTextHandler(e.logs, nil)),
		quota: map[string]eventQuota{}, stuck: map[string]map[string]bool{}, warned: map[string]bool{}}
	return e
}

// folder creates the drop folder of inst and returns it.
func (e *pickupEnv) folder(t *testing.T, inst string) string {
	t.Helper()
	dir := eventdrop.Dir(e.root, inst)
	if err := os.MkdirAll(dir, 0o770); err != nil {
		t.Fatal(err)
	}
	return dir
}

// drop writes an event the way an instance does.
func drop(t *testing.T, dir string, ev notifier.Event) {
	t.Helper()
	if err := eventdrop.Write(dir, ev, nil); err != nil {
		t.Fatal(err)
	}
}

// eventBytes is the content of an event file of the current format.
func eventBytes(t *testing.T, stack string) []byte {
	t.Helper()
	dir := t.TempDir()
	drop(t, dir, notifier.Event{Type: notifier.EventFailed, Stack: stack})
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("%v, %v", entries, err)
	}
	data, err := os.ReadFile(filepath.Join(dir, entries[0].Name()))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func writeFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0o640); err != nil {
		t.Fatal(err)
	}
}

func dropNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

func TestADroppedEventReachesTheHostChannelThatSelectedItAndIsRemoved(t *testing.T) {
	state := filepath.Join(t.TempDir(), "state")
	if err := os.Mkdir(state, 0o700); err != nil {
		t.Fatal(err)
	}
	sender := &fakeSender{}
	secrets := &redact.Redactor{}
	creds, err := hostvault.Open(state, secrets.Add, 0)
	if err != nil {
		t.Fatal(err)
	}
	n, err := newHostNotify(state, filepath.Join(state, "display-name.json"), "v9.9.9", creds, secrets, sender, slog.New(slog.NewTextHandler(&lockedBuffer{}, nil)))
	if err != nil {
		t.Fatal(err)
	}
	ops, quiet := inventedWebhook("ops", "failed"), inventedWebhook("quiet", "succeeded")
	s := &server{notify: n}
	for _, a := range []control.NotifyAddArgs{ops, quiet} {
		raw, _ := json.Marshal(a)
		if _, err := s.notifyAdd(&call{args: raw}); err != nil {
			t.Fatal(err)
		}
	}
	e := newPickupEnv(t)
	e.p.submit = n.submit
	dir := e.folder(t, aliceDrop)
	drop(t, dir, notifier.Event{Type: notifier.EventFailed, Stack: "web", Run: "run-1"})
	writeFile(t, filepath.Join(dir, eventdrop.TempPrefix+"still-written"), []byte("{"))
	e.p.pickup()
	n.close()
	got := sender.messages()
	if len(got) != 1 || got[0].msg.Event != notifier.EventFailed || got[0].ch.(kitnotify.Webhook).URL != ops.Secret {
		t.Fatalf("sent = %+v", got)
	}
	if left := dropNames(t, dir); len(left) != 1 || left[0] != eventdrop.TempPrefix+"still-written" {
		t.Fatalf("left in the drop folder: %v", left)
	}
	if e.logs.String() != "" {
		t.Fatalf("the pickup logged: %s", e.logs)
	}
}

func TestForeignLinkedOversizedAndUnknownFilesAreDiscardedAndReported(t *testing.T) {
	e := newPickupEnv(t)
	alice := e.folder(t, aliceDrop)
	elsewhere := filepath.Join(t.TempDir(), "elsewhere.json")
	writeFile(t, elsewhere, eventBytes(t, "web"))
	if err := os.Symlink(elsewhere, filepath.Join(alice, "link.json")); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(elsewhere, filepath.Join(alice, "hardlink.json")); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(filepath.Join(alice, "pipe.json"), 0o640); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(alice, "oversized.json"), make([]byte, eventdrop.MaxFileBytes+1))
	writeFile(t, filepath.Join(alice, "newer.json"), []byte(`{"schema":99,"type":"failed","added_later":true}`))
	writeFile(t, filepath.Join(e.folder(t, malloryDrop), "foreign.json"), eventBytes(t, "web"))
	writeFile(t, filepath.Join(e.folder(t, ghostDrop), "orphan.json"), eventBytes(t, "web"))

	e.p.pickup()
	if len(e.sent) != 0 {
		t.Fatalf("sent = %+v", e.sent)
	}
	logs := e.logs.String()
	for file, reason := range map[string]string{
		"link.json": "link", "hardlink.json": "more than one name", "pipe.json": "not a regular file",
		"oversized.json": "too large", "newer.json": "format number 99", "foreign.json": "does not belong",
		"orphan.json": "does not exist",
	} {
		if !strings.Contains(logs, "file="+file) || !strings.Contains(logs, reason) {
			t.Errorf("the discarded %s is not reported with %q: %s", file, reason, logs)
		}
	}
	if got := strings.Count(logs, "is discarded"); got != 7 {
		t.Errorf("%d reports for 7 discarded files: %s", got, logs)
	}
	for _, inst := range []string{aliceDrop, malloryDrop, ghostDrop} {
		if left := dropNames(t, eventdrop.Dir(e.root, inst)); len(left) != 0 {
			t.Errorf("left in the folder of %s: %v", inst, left)
		}
	}
	if _, err := os.Stat(elsewhere); err != nil {
		t.Fatalf("the target of the links is gone: %v", err)
	}
}

func TestEventsAboveTheLimitAreDiscardedWithOneReport(t *testing.T) {
	e := newPickupEnv(t)
	dir := e.folder(t, aliceDrop)
	data := eventBytes(t, "web")
	fill := func(from, to int) {
		for i := from; i < to; i++ {
			writeFile(t, filepath.Join(dir, fmt.Sprintf("%06d.json", i)), data)
		}
	}
	fill(0, eventsPerWindow+5)
	e.p.pickup()
	fill(eventsPerWindow+5, eventsPerWindow+8)
	e.now = e.now.Add(floodWindow - time.Second)
	e.p.pickup()
	if len(e.sent) != eventsPerWindow {
		t.Fatalf("%d events sent, want the limit of %d", len(e.sent), eventsPerWindow)
	}
	if got := strings.Count(e.logs.String(), "more events than"); got != 1 {
		t.Fatalf("%d reports of the flood: %s", got, e.logs)
	}
	if left := dropNames(t, dir); len(left) != 0 {
		t.Fatalf("left in the drop folder: %d files", len(left))
	}
	e.now = e.now.Add(time.Second)
	fill(0, 1)
	e.p.pickup()
	if len(e.sent) != eventsPerWindow+1 {
		t.Fatal("the next window takes no event")
	}
}

// A file the service cannot remove is never sent, and reported once while it stays.
func TestAFileThatCannotBeRemovedIsNotSentAndReportedOnce(t *testing.T) {
	e := newPickupEnv(t)
	dir := e.folder(t, aliceDrop)
	if err := os.Mkdir(filepath.Join(dir, "folder.json"), 0o700); err != nil {
		t.Fatal(err)
	}
	drop(t, dir, notifier.Event{Type: notifier.EventSucceeded, Stack: "web"})
	e.p.pickup()
	e.p.pickup()
	if len(e.sent) != 1 || e.sent[0].Stack != "web" {
		t.Fatalf("sent = %+v", e.sent)
	}
	if got := strings.Count(e.logs.String(), "cannot be removed"); got != 1 {
		t.Fatalf("%d reports: %s", got, e.logs)
	}
}

// Without drop folders, as on a host without deploy instances, the service runs as ever; with them it looks
// into them right at the start.
func TestTheServiceRunsWithoutDropFoldersAndPicksUpAtTheStart(t *testing.T) {
	missing := startCfg(t, func(net.Conn) (uint32, error) { return 0, nil }, func(dir string, c *Config) {
		c.notifySender, c.InstanceEvents = &fakeSender{}, filepath.Join(dir, "no-drops")
	})
	if err := missing.status(); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(missing.logs.String(), "level=WARN") {
		t.Fatalf("the missing drop folders are reported: %s", missing.logs)
	}

	root := filepath.Join(t.TempDir(), "drops")
	foreign := filepath.Join(root, malloryDrop, "foreign.json")
	if err := os.MkdirAll(filepath.Dir(foreign), 0o770); err != nil {
		t.Fatal(err)
	}
	writeFile(t, foreign, eventBytes(t, "web"))
	e := startCfg(t, func(net.Conn) (uint32, error) { return 0, nil }, func(stateDir string, c *Config) {
		follow, err := notifier.OpenFollowAllow(stateDir)
		if err == nil {
			_, err = follow.Set(malloryDrop, true)
		}
		if err != nil {
			t.Fatal(err)
		}
		c.notifySender, c.InstanceEvents, c.PasswdFile = &fakeSender{}, root, dropPasswd(t)
	})
	deadline := testwait.Deadline(10 * time.Second)
	for !strings.Contains(e.logs.String(), "is discarded") {
		if time.Now().After(deadline) {
			t.Fatalf("the pickup did not run at the start: %s", e.logs)
		}
		time.Sleep(5 * time.Millisecond)
	}
	if _, err := os.Lstat(foreign); !os.IsNotExist(err) {
		t.Fatalf("the foreign file is still there: %v", err)
	}
}

func TestTheOriginOfAnEventIsItsFolderAndTheSystemInstanceHasNone(t *testing.T) {
	e := newPickupEnv(t)
	drop(t, e.folder(t, aliceDrop), notifier.Event{Type: notifier.EventFailed, Stack: "web"})
	want := 1
	// The files of the system instance must belong to root, so only a test run as root can drop one.
	if os.Getuid() == 0 {
		drop(t, e.folder(t, eventdrop.SystemInstance), notifier.Event{Type: notifier.EventFailed, Stack: "web"})
		want = 2
	}
	e.p.pickup()
	if len(e.sent) != want {
		t.Fatalf("sent = %+v", e.sent)
	}
	for _, ev := range e.sent {
		if ev.Instance != aliceDrop && !(os.Getuid() == 0 && ev.Instance == "") {
			t.Fatalf("origin = %q", ev.Instance)
		}
	}
}

func TestTheFolderOfAnInstanceThatMayNotFollowIsEmptiedUnreadWithOneReport(t *testing.T) {
	const erin = "example-erin"
	e := newPickupEnv(t)
	dir := e.folder(t, erin)
	drop(t, dir, notifier.Event{Type: notifier.EventFailed, Stack: "web"})
	drop(t, dir, notifier.Event{Type: notifier.EventFailed, Stack: "api"})
	e.p.pickup()
	if len(e.sent) != 0 || len(dropNames(t, dir)) != 0 {
		t.Fatalf("sent = %+v, left = %v", e.sent, dropNames(t, dir))
	}
	drop(t, dir, notifier.Event{Type: notifier.EventFailed, Stack: "web"})
	e.p.pickup()
	if n := strings.Count(e.logs.String(), "not allowed to follow"); n != 1 || strings.Contains(e.logs.String(), "web") {
		t.Fatalf("report count %d, log %s", n, e.logs.String())
	}
	if len(e.sent) != 0 || len(dropNames(t, dir)) != 0 {
		t.Fatalf("sent = %+v, left = %v", e.sent, dropNames(t, dir))
	}
	// Once listed, the files are read and sent with their origin.
	if _, err := e.follow.Set(erin, true); err != nil {
		t.Fatal(err)
	}
	drop(t, dir, notifier.Event{Type: notifier.EventFailed, Stack: "web"})
	e.p.pickup()
	// erin has no account in the invented passwd file, so the file is discarded after the owner check, not sent.
	if len(dropNames(t, dir)) != 0 || len(e.sent) != 0 {
		t.Fatalf("sent = %+v, left = %v", e.sent, dropNames(t, dir))
	}
	if !strings.Contains(e.logs.String(), "is discarded") {
		t.Fatalf("a listed instance was not read: %s", e.logs.String())
	}
	// Taken off again, a new report is made for it.
	if _, err := e.follow.Set(erin, false); err != nil {
		t.Fatal(err)
	}
	drop(t, dir, notifier.Event{Type: notifier.EventFailed, Stack: "web"})
	e.p.pickup()
	if n := strings.Count(e.logs.String(), "not allowed to follow"); n != 2 {
		t.Fatalf("report count %d", n)
	}
}

func TestEventsOfAListedInstanceAreSentAndTheListNeedsRootToChange(t *testing.T) {
	var peer atomic.Uint32
	e := startNotify(t, &peer, &fakeSender{})
	allow := true
	for _, uid := range []uint32{4100, 4102} {
		peer.Store(uid)
		code := control.CodeNotRoot
		if uid == 4102 {
			code = control.CodeNotAdmin
		}
		wantCode(t, e.do(control.NotifyFollowAllowCommand, control.NotifyFollowAllowArgs{User: "example-admin", Allowed: &allow}, nil), code)
	}
	peer.Store(0)
	for _, bad := range []control.NotifyFollowAllowArgs{{User: "system", Allowed: &allow}, {User: "../x", Allowed: &allow}, {User: "example-admin"}, {Allowed: &allow}} {
		wantCode(t, e.do(control.NotifyFollowAllowCommand, bad, nil), control.CodeBadRequest)
	}
	var res control.NotifyFollowAllowedResult
	if err := e.do(control.NotifyFollowAllowCommand, control.NotifyFollowAllowArgs{User: "example-admin", Allowed: &allow}, &res); err != nil || len(res.Users) != 1 {
		t.Fatalf("allow = %+v, %v", res, err)
	}
	peer.Store(4100)
	if err := e.do(control.NotifyFollowAllowedCommand, nil, &res); err != nil || len(res.Users) != 1 || res.Users[0] != "example-admin" {
		t.Fatalf("allowed = %+v, %v", res, err)
	}
}
