package service

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/notify"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/credentials"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

const noticeToken = "notice-token-not-real"

type noticeEnv struct {
	dir string
	// eventDir is the drop folder for the host service; empty means none.
	eventDir string
	srv      *httptest.Server
	opts     notify.Options
	logs     *bytes.Buffer
	mu       sync.Mutex
	bodies   []string
	status   int
}

func newNoticeEnv(t *testing.T) *noticeEnv {
	t.Helper()
	e := &noticeEnv{dir: filepath.Join(t.TempDir(), "state"), logs: &bytes.Buffer{}, status: http.StatusOK}
	e.srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		e.mu.Lock()
		e.bodies = append(e.bodies, string(b))
		status := e.status
		e.mu.Unlock()
		w.WriteHeader(status)
		if status != http.StatusOK {
			_, _ = io.WriteString(w, "rejected "+noticeToken)
		}
	}))
	t.Cleanup(e.srv.Close)
	pool := x509.NewCertPool()
	pool.AddCert(e.srv.Certificate())
	e.opts = notify.Options{TLS: &tls.Config{RootCAs: pool}, Backoff: time.Millisecond, Interval: time.Nanosecond}
	return e
}

// start opens a notification service over the state directory, as a started service does.
func (e *noticeEnv) start(t *testing.T) *notifyService {
	t.Helper()
	var secrets redact.Redactor
	store, err := credentials.Open(e.dir, secrets.Add)
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(redactHandler{next: slog.NewTextHandler(&lockedWriter{mu: &e.mu, w: e.logs}, nil), r: &secrets})
	n, err := newNotifyService(e.dir, e.eventDir, filepath.Join(e.dir, "display-name.json"), store, e.opts, &secrets, "test", nil, log)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

type lockedWriter struct {
	mu *sync.Mutex
	w  io.Writer
}

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}

func (e *noticeEnv) count() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.bodies)
}

func (e *noticeEnv) await(t *testing.T, n int) {
	t.Helper()
	for deadline := testwait.Deadline(10 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		if e.count() >= n {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("saw %d of %d requests", e.count(), n)
		}
	}
}

func (e *noticeEnv) add(t *testing.T, n *notifyService, name string, events ...string) {
	t.Helper()
	raw, _ := json.Marshal(control.NotifyAddArgs{
		Name: name, Type: control.NotifyWebhook, Events: events, Secret: e.srv.URL + "/hook/" + noticeToken, Key: "signing-key-not-real",
	})
	if _, err := n.handleAdd(context.Background(), raw); err != nil {
		t.Fatal(err)
	}
}

func notice(version string) UpdateNotice {
	return UpdateNotice{Stack: "web", Items: []engine.UpdateItem{
		{Variable: "WEB_VERSION", Current: "1.0.0", Selected: version, Status: engine.UpdateAvailable},
		{Variable: "DB_VERSION", Current: "2.0.0", Selected: "2.0.0", Status: engine.UpdateCurrent},
	}}
}

func TestUpdateNoticeIsSentOncePerVersionAcrossARestart(t *testing.T) {
	e := newNoticeEnv(t)
	first := e.start(t)
	e.add(t, first, "ops", "update-available")

	first.updateAvailable(notice("1.1.0"))
	e.await(t, 1)
	first.updateAvailable(notice("1.1.0"))
	first.close()

	second := e.start(t)
	defer second.close()
	second.updateAvailable(notice("1.1.0"))
	second.updateAvailable(notice("1.2.0"))
	second.close()
	e.await(t, 2)
	if got := e.count(); got != 2 {
		t.Fatalf("receiver saw %d requests, want 2", got)
	}
	if !strings.Contains(e.bodies[0], `"available":"1.1.0"`) || !strings.Contains(e.bodies[1], `"available":"1.2.0"`) ||
		strings.Contains(e.bodies[0], "DB_VERSION") {
		t.Fatalf("bodies = %q", e.bodies)
	}
}

func TestUpdateNoticeWaitsForAChannelThatSelectsIt(t *testing.T) {
	e := newNoticeEnv(t)
	n := e.start(t)
	defer n.close()
	e.add(t, n, "ops", "failed")
	n.updateAvailable(notice("1.1.0"))
	e.add(t, n, "updates", "update-available")
	n.updateAvailable(notice("1.1.0"))
	e.await(t, 1)
	n.close()
	if got := e.count(); got != 1 {
		t.Fatalf("receiver saw %d requests, want 1", got)
	}
}

func TestFailedDeliveryNeverLogsTheCredential(t *testing.T) {
	e := newNoticeEnv(t)
	e.status = http.StatusInternalServerError
	n := e.start(t)
	e.add(t, n, "ops")
	n.runEvent(engine.Event{Kind: engine.ResultFailed, Stack: "web", Run: "r1", Commit: "0123456789abcdef", Error: "check failed"})
	e.await(t, 3)
	n.close()
	e.mu.Lock()
	out := e.logs.String()
	e.mu.Unlock()
	if !strings.Contains(out, "notification not delivered") || strings.Contains(out, noticeToken) || strings.Contains(out, "signing-key-not-real") {
		t.Fatalf("log = %s", out)
	}
}

func TestMonitorRepairEventsReachTheirChannels(t *testing.T) {
	e := newNoticeEnv(t)
	n := e.start(t)
	e.add(t, n, "ops", "recovery-failed", "recovered")
	since := time.Date(2026, 5, 4, 3, 0, 0, 0, time.UTC)
	n.monitorEvent(MonitorEvent{Stack: "web", Kind: engine.FailureExited, Container: "web-app-1", Since: since, Time: since})
	n.monitorEvent(MonitorEvent{Stack: "web", Kind: engine.FailureExited, Container: "web-app-1", Halted: true, Attempts: 3,
		Since: since, Time: since.Add(22 * time.Minute)})
	n.monitorEvent(MonitorEvent{Stack: "web", Kind: engine.FailureExited, Container: "web-app-1", Recovered: true, Restarted: true,
		Since: since, Time: since.Add(2 * time.Minute)})
	e.await(t, 2)
	n.close()
	if got := e.count(); got != 2 {
		t.Fatalf("receiver saw %d requests, want 2", got)
	}
	if !strings.Contains(e.bodies[0], `"event":"recovery-failed"`) || !strings.Contains(e.bodies[0], `"attempts":3`) ||
		!strings.Contains(e.bodies[1], `"event":"recovered"`) || !strings.Contains(e.bodies[1], `"restarted":true`) {
		t.Fatalf("bodies = %q", e.bodies)
	}
}

func TestMonitorReadinessEventsReachTheirChannels(t *testing.T) {
	e := newNoticeEnv(t)
	n := e.start(t)
	e.add(t, n, "ops", "not-ready", "ready")
	since := time.Date(2026, 5, 4, 3, 0, 0, 0, time.UTC)
	n.monitorEvent(MonitorEvent{Stack: "web", Kind: engine.FailureExited, Container: "web-app-1", Since: since, Time: since})
	n.monitorEvent(MonitorEvent{Stack: "web", Kind: engine.FailureNotReady, Since: since, Time: since})
	n.monitorEvent(MonitorEvent{Stack: "web", Kind: engine.FailureNotReady, Recovered: true, Since: since, Time: since.Add(time.Minute)})
	e.await(t, 2)
	n.close()
	if got := e.count(); got != 2 {
		t.Fatalf("receiver saw %d requests, want 2", got)
	}
	if !strings.Contains(e.bodies[0], `"event":"not-ready"`) || !strings.Contains(e.bodies[1], `"event":"ready"`) {
		t.Fatalf("bodies = %q", e.bodies)
	}
}

func TestRollbackEventDeliversTheFindingsAndNoContainerText(t *testing.T) {
	e := newNoticeEnv(t)
	n := e.start(t)
	e.add(t, n, "ops", "rolled-back")
	n.runEvent(engine.Event{Kind: engine.ResultRolledBack, Stack: "web", Run: "r1", Commit: "0123456789abcdef", Error: "check failed",
		Findings: engine.Findings{More: 1, Containers: []engine.ContainerFinding{{Service: "api", State: "exited", ExitCode: 137, OOMKilled: true, Restarts: 4}}}})
	e.await(t, 1)
	n.close()
	e.mu.Lock()
	defer e.mu.Unlock()
	body := e.bodies[0]
	for _, want := range []string{`"service":"api"`, `"state":"exited"`, `"exit_code":137`, `"oom_killed":true`, `"restarts":4`, `"findings_more":1`} {
		if !strings.Contains(body, want) {
			t.Fatalf("body lacks %s: %s", want, body)
		}
	}
}

func TestUpdateNoticeNamesASharedVariableOnce(t *testing.T) {
	e := newNoticeEnv(t)
	n := e.start(t)
	defer n.close()
	e.add(t, n, "ops", "update-available")
	item := engine.UpdateItem{Variable: "APP_VERSION", Current: "1.0.0", Selected: "1.1.0", Status: engine.UpdateAvailable}
	shared := []engine.UpdateItem{item, item, item}
	if got := onePerVariable(shared); len(got) != 1 {
		t.Fatalf("onePerVariable = %+v, want one item", got)
	}
	n.updateAvailable(UpdateNotice{Stack: "web", Items: shared})
	e.await(t, 1)
	n.close()
	if got := strings.Count(e.bodies[0], "APP_VERSION"); got != 1 {
		t.Fatalf("variable named %d times in %q", got, e.bodies[0])
	}
}

func TestRollbackEventSendsLogLinesOnlyToTheChannelThatTurnedThemOn(t *testing.T) {
	e := newNoticeEnv(t)
	n := e.start(t)
	e.add(t, n, "plain", "rolled-back")
	raw, _ := json.Marshal(control.NotifyAddArgs{Name: "logs", Type: control.NotifyWebhook, Events: []string{"rolled-back"}, SendLogs: true,
		Secret: e.srv.URL + "/hook/" + noticeToken, Key: "signing-key-not-real"})
	if _, err := n.handleAdd(context.Background(), raw); err != nil {
		t.Fatal(err)
	}
	n.runEvent(engine.Event{Kind: engine.ResultRolledBack, Stack: "web", Run: "r1", Commit: "0123456789abcdef",
		Findings: engine.Findings{Containers: []engine.ContainerFinding{{Service: "api", State: "exited", ExitCode: 1, Lines: []string{"fatal: out of beer"}}}}})
	e.await(t, 2)
	n.close()
	e.mu.Lock()
	defer e.mu.Unlock()
	with := 0
	for _, b := range e.bodies {
		if strings.Contains(b, "fatal: out of beer") {
			with++
		}
	}
	if with != 1 {
		t.Fatalf("%d of %d bodies carry the log line: %q", with, len(e.bodies), e.bodies)
	}
}

// addSlack adds a Slack channel with the default settings: it collects every event that is not urgent.
func (e *noticeEnv) addSlack(t *testing.T, n *notifyService, name string, events ...string) {
	t.Helper()
	raw, _ := json.Marshal(control.NotifyAddArgs{Name: name, Type: control.NotifySlack, Events: events, Secret: e.srv.URL + "/slack/" + noticeToken})
	if _, err := n.handleAdd(context.Background(), raw); err != nil {
		t.Fatal(err)
	}
}

func (e *noticeEnv) body(i int) string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.bodies[i]
}

func TestStopSendsWhatAChannelCollected(t *testing.T) {
	e := newNoticeEnv(t)
	n := e.start(t)
	e.addSlack(t, n, "chat")
	since := time.Date(2026, 5, 4, 3, 0, 0, 0, time.UTC)
	n.runEvent(engine.Event{Kind: engine.ResultFailed, Stack: "web", Run: "r1", Commit: "0123456789abcdef"})
	n.monitorEvent(MonitorEvent{Stack: "db", Kind: engine.FailureNotReady, Since: since, Time: since})
	if got := e.count(); got != 0 {
		t.Fatalf("%d requests before the digest wait ended", got)
	}
	n.close()
	if got := e.count(); got != 1 || !strings.Contains(e.body(0), "Summary of 2 events") {
		t.Fatalf("%d requests: %q", got, e.bodies)
	}
}

func TestUpdateNoticeNotDeliveredIsReportedAgain(t *testing.T) {
	e := newNoticeEnv(t)
	e.status = http.StatusInternalServerError
	first := e.start(t)
	e.addSlack(t, first, "chat", "update-available")
	first.updateAvailable(notice("1.1.0"))
	first.close()
	failed := e.count()
	if failed == 0 {
		t.Fatal("the collected notice was not sent at the stop")
	}
	e.mu.Lock()
	e.status = http.StatusOK
	e.mu.Unlock()
	for range 2 {
		next := e.start(t)
		// A notice on its way is not collected twice.
		next.updateAvailable(notice("1.1.0"))
		next.updateAvailable(notice("1.1.0"))
		next.close()
	}
	if got := e.count(); got != failed+1 {
		t.Fatalf("receiver saw %d requests after the failure, want 1", got-failed)
	}
	if body := e.body(failed); !strings.Contains(body, "Update available for stack web") || strings.Count(body, "1.1.0") != 1 {
		t.Fatalf("body = %q", body)
	}
}
