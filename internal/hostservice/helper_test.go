package hostservice

import (
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
	"github.com/castrowithcee/qatlas-host/internal/host/roothelper"
)

// fakeHelper answers every connection with answer after it read the request to its end, as the helper does. The
// requests it read are sent on the returned channel.
func fakeHelper(t *testing.T, answer roothelper.Response) (string, chan roothelper.Request) {
	t.Helper()
	socket := filepath.Join(t.TempDir(), "h.sock")
	l, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	seen := make(chan roothelper.Request, 8)
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			data, _ := io.ReadAll(conn)
			var req roothelper.Request
			_ = json.Unmarshal(data, &req)
			seen <- req
			out, _ := json.Marshal(answer)
			_, _ = conn.Write(out)
			_ = conn.Close()
		}
	}()
	return socket, seen
}

func startHelper(t *testing.T, socket string) env {
	t.Helper()
	return startWith(t, func(net.Conn) (uint32, error) { return 4100, nil }, func(c *Config) { c.helperSocket = socket })
}

func result(t *testing.T, v any) roothelper.Response {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return roothelper.Response{Result: data}
}

func TestAuthEventsGoThroughTheHelperAndAreLoggedWithoutTheirContent(t *testing.T) {
	socket, seen := fakeHelper(t, result(t, roothelper.AuthEvents{Events: []roothelper.AuthEvent{
		{User: "demo\x1b[31m", From: "192.0.2.7", Success: true}}}))
	e := startHelper(t, socket)
	var res control.HostAuthEventsResult
	if err := e.do(control.HostAuthEventsCommand, control.HostAuthEventsArgs{Since: "2026-01-02T00:00:00Z"}, &res); err != nil {
		t.Fatal(err)
	}
	if len(res.Events) != 1 || res.Events[0].User != "demo?[31m" || !res.Events[0].Success {
		t.Fatalf("events = %+v", res.Events)
	}
	if req := <-seen; req.Task != roothelper.TaskAuthEvents || !strings.Contains(string(req.Args), `"since":1767312000`) {
		t.Errorf("request = %s %s", req.Task, req.Args)
	}
	got := e.entries(t)
	if len(got) != 1 || got[0].Entry.Action != auditlog.OperationHelperAuthEvents || got[0].Entry.Result != auditlog.ResultSuccess {
		t.Fatalf("log = %+v", got)
	}
	files, _ := filepath.Glob(filepath.Join(e.stateDir, "logs", "*.jsonl"))
	for _, f := range files {
		data, _ := os.ReadFile(f)
		if strings.Contains(string(data), "demo") || strings.Contains(string(data), "192.0.2.7") {
			t.Errorf("the log carries a user or an address: %s", data)
		}
	}
}

func TestSSHKeysAreLoggedUnderTheirTask(t *testing.T) {
	socket, _ := fakeHelper(t, result(t, roothelper.SSHKeys{Keys: []roothelper.SSHKey{{User: "demo", Fingerprint: "SHA256:invented"}}}))
	e := startHelper(t, socket)
	var res control.HostSSHKeysResult
	if err := e.do(control.HostSSHKeysCommand, nil, &res); err != nil || len(res.Keys) != 1 {
		t.Fatalf("keys = %+v, %v", res, err)
	}
	if got := e.entries(t); len(got) != 1 || got[0].Entry.Action != auditlog.OperationHelperSSHKeys {
		t.Fatalf("log = %+v", got)
	}
}

func TestHelperFailuresAreLoggedWithAShortCode(t *testing.T) {
	for name, tc := range map[string]struct {
		socket func(t *testing.T) string
		code   string
	}{
		"unknown task": {func(t *testing.T) string {
			s, _ := fakeHelper(t, roothelper.Response{Error: roothelper.CodeUnknownTask})
			return s
		}, "helper-unknown-task"},
		"invented code": {func(t *testing.T) string { s, _ := fakeHelper(t, roothelper.Response{Error: "x\nforged"}); return s }, "helper-failed"},
		"no socket":     {func(t *testing.T) string { return filepath.Join(t.TempDir(), "missing.sock") }, control.CodeHelperUnavailable},
	} {
		t.Run(name, func(t *testing.T) {
			e := startHelper(t, tc.socket(t))
			var res control.HostSSHKeysResult
			var ce *control.Error
			if err := e.do(control.HostSSHKeysCommand, nil, &res); !errors.As(err, &ce) || ce.Code != tc.code {
				t.Fatalf("error = %v, want code %s", err, tc.code)
			}
			got := e.entries(t)
			if len(got) != 1 || got[0].Entry.Result != auditlog.ResultFailure || got[0].Entry.ErrorCode != tc.code {
				t.Fatalf("log = %+v", got)
			}
		})
	}
}

func TestAuthEventsRefuseABadTimeAndCutLongLists(t *testing.T) {
	events := make([]roothelper.AuthEvent, maxHelperEvents+5)
	socket, _ := fakeHelper(t, result(t, roothelper.AuthEvents{Events: events}))
	e := startHelper(t, socket)
	var res control.HostAuthEventsResult
	var ce *control.Error
	if err := e.do(control.HostAuthEventsCommand, control.HostAuthEventsArgs{Since: "yesterday"}, &res); !errors.As(err, &ce) || ce.Code != control.CodeBadRequest {
		t.Errorf("bad time = %v", err)
	}
	if err := e.do(control.HostAuthEventsCommand, nil, &res); err != nil || len(res.Events) != maxHelperEvents || !res.Truncated {
		t.Errorf("events = %d truncated %v, %v", len(res.Events), res.Truncated, err)
	}
}

func TestSoftwareBansGoThroughTheHelperAndAreLoggedUnderTheirTask(t *testing.T) {
	socket, seen := fakeHelper(t, result(t, roothelper.Fail2banBans{State: roothelper.Fail2banOK, Skipped: 1, Bans: []roothelper.Ban{
		{Jail: "sshd", Address: "198.51.100.2", Since: time.Unix(1767312000, 0).UTC()},
		{Jail: "demo\x1b[31m", Address: "192.0.2.7", Since: time.Unix(1767312000, 0).UTC()}}}))
	e := startHelper(t, socket)
	var res control.SoftwareBansResult
	if err := e.do(control.HostSoftwareBansCommand, nil, &res); err != nil {
		t.Fatal(err)
	}
	if len(res.Tools) != 2 || res.Tools[0] != (control.SoftwareBanTool{Tool: "fail2ban", State: control.BanStateOK}) ||
		res.Tools[1] != (control.SoftwareBanTool{Tool: "crowdsec", State: control.BanStateNotInstalled}) ||
		len(res.Bans) != 2 || res.Bans[0].Jail != "demo?[31m" || res.Bans[1].Address != "198.51.100.2" || res.Bans[1].Tool != "fail2ban" || res.Skipped != 1 {
		t.Fatalf("result = %+v", res)
	}
	if req := <-seen; req.Task != roothelper.TaskFail2banBans {
		t.Errorf("request = %s", req.Task)
	}
	if got := e.entries(t); len(got) != 1 || got[0].Entry.Action != auditlog.OperationHelperFail2banBans {
		t.Fatalf("log = %+v", got)
	}
	if err := e.do(control.HostSoftwareBansCommand, map[string]string{"jail": "sshd"}, &res); err == nil {
		t.Error("arguments were accepted")
	}
}

func TestSoftwareBansNameAToolThatIsNotThere(t *testing.T) {
	socket, _ := fakeHelper(t, result(t, roothelper.Fail2banBans{State: roothelper.Fail2banNotInstalled}))
	e := startHelper(t, socket)
	var res control.SoftwareBansResult
	if err := e.do(control.HostSoftwareBansCommand, nil, &res); err != nil || res.Tools[0].State != control.BanStateNotInstalled || len(res.Bans) != 0 {
		t.Errorf("result = %+v, %v", res, err)
	}
}
