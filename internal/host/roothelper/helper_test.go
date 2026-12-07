package roothelper

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
)

var testNow = time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)

type fixture struct {
	helper  *Helper
	log     bytes.Buffer
	lines   []string
	since   []time.Time
	kept    [][]int // the capabilities each run restricted itself to
	capErr  error
	keyBlob string // base64 body of the key of demo-admin
	keyFP   string
}

// newFixture builds a host with root, a second UID 0 account, demo-admin with one key and demo-link whose
// .ssh is a link.
func newFixture(t *testing.T) *fixture {
	t.Helper()
	dir := t.TempDir()
	adminHome := filepath.Join(dir, "demo-admin")
	linkHome := filepath.Join(dir, "demo-link")
	for _, d := range []string{filepath.Join(adminHome, ".ssh"), linkHome} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(adminHome, ".ssh"), filepath.Join(linkHome, ".ssh")); err != nil {
		t.Fatal(err)
	}
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	key, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	blob := base64.StdEncoding.EncodeToString(key.Marshal())
	line := "ssh-ed25519 " + blob + " demo-secret-comment\n"
	if err := os.WriteFile(filepath.Join(adminHome, ".ssh", "authorized_keys"), []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	passwd := "root:x:0:0:root:" + filepath.Join(dir, "root") + ":/bin/sh\n" +
		"demo-toor:x:0:0::" + filepath.Join(dir, "root") + ":/bin/sh\n" +
		"demo-admin:x:1000:1000::" + adminHome + ":/bin/sh\n" +
		"demo-link:x:1001:1001::" + linkHome + ":/bin/sh\n"
	passwdPath := filepath.Join(dir, "passwd")
	if err := os.WriteFile(passwdPath, []byte(passwd), 0o644); err != nil {
		t.Fatal(err)
	}
	host := hostadmin.NewHost(true)
	host.PasswdPath = passwdPath
	host.GroupPath = filepath.Join(dir, "missing-group")
	host.ShadowPath = filepath.Join(dir, "missing-shadow")
	f := &fixture{keyBlob: blob, keyFP: ssh.FingerprintSHA256(key)}
	f.helper = &Helper{Host: host, Now: func() time.Time { return testNow }, Log: &f.log,
		Restrict: func(keep []int) error { f.kept = append(f.kept, keep); return f.capErr },
		Journal: func(_ context.Context, since time.Time, each func([]byte) bool) error {
			f.since = append(f.since, since)
			for _, l := range f.lines {
				if !each([]byte(l)) {
					break
				}
			}
			return nil
		}}
	return f
}

func (f *fixture) serve(t *testing.T, request string) (Response, string) {
	t.Helper()
	var out bytes.Buffer
	if err := f.helper.Serve(context.Background(), strings.NewReader(request), &out); err != nil {
		t.Fatal(err)
	}
	var resp Response
	if err := json.Unmarshal(out.Bytes(), &resp); err != nil {
		t.Fatalf("answer %q: %v", out.String(), err)
	}
	return resp, out.String()
}

func sinceArg(d time.Duration) string { return strconv.FormatInt(testNow.Add(d).Unix(), 10) }

func TestRefusesUnknownTasksAndForeignInput(t *testing.T) {
	hour := sinceArg(-time.Hour)
	cases := map[string]struct{ request, code string }{
		"unknown task":            {`{"task":"run-command","args":{"command":"id"}}`, CodeUnknownTask},
		"empty task":              {`{"task":""}`, CodeUnknownTask},
		"unknown top field":       {`{"task":"ssh-keys","path":"/etc/shadow"}`, CodeInvalidRequest},
		"unknown argument":        {`{"task":"auth-events","args":{"since":` + hour + `,"unit":"sshd"}}`, CodeInvalidRequest},
		"argument for ssh-keys":   {`{"task":"ssh-keys","args":{"user":"root"}}`, CodeInvalidRequest},
		"args not an object":      {`{"task":"ssh-keys","args":"/root"}`, CodeInvalidRequest},
		"missing since":           {`{"task":"auth-events"}`, CodeInvalidRequest},
		"since as text":           {`{"task":"auth-events","args":{"since":"-1h"}}`, CodeInvalidRequest},
		"since with fraction":     {`{"task":"auth-events","args":{"since":1.5}}`, CodeInvalidRequest},
		"since in the future":     {`{"task":"auth-events","args":{"since":` + sinceArg(time.Minute) + `}}`, CodeInvalidRequest},
		"since beyond lookback":   {`{"task":"auth-events","args":{"since":` + sinceArg(-MaxLookback-time.Hour) + `}}`, CodeInvalidRequest},
		"second request":          {`{"task":"ssh-keys"}{"task":"ssh-keys"}`, CodeInvalidRequest},
		"not JSON":                {`ssh-keys`, CodeInvalidRequest},
		"empty":                   {``, CodeInvalidRequest},
		"request above the limit": {`{"task":"ssh-keys"}` + strings.Repeat(" ", MaxRequestBytes), CodeInvalidRequest},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			resp, _ := f.serve(t, c.request)
			if resp.Error != c.code || resp.Result != nil {
				t.Errorf("answer = %+v, want error %s", resp, c.code)
			}
			if len(f.since) != 0 {
				t.Error("a refused request read the journal")
			}
			if strings.Contains(f.log.String(), "run-command") {
				t.Errorf("the log repeats a task name of the request: %q", f.log.String())
			}
		})
	}
}

func journalLine(at time.Time, message string) string {
	data, _ := json.Marshal(map[string]any{"__REALTIME_TIMESTAMP": strconv.FormatInt(at.UnixMicro(), 10), "MESSAGE": message})
	return string(data)
}

func TestAuthEventsHoldTheFieldsOnly(t *testing.T) {
	f := newFixture(t)
	at := testNow.Add(-time.Minute)
	fp := "SHA256:" + strings.Repeat("A", 43)
	f.lines = []string{
		journalLine(at, "Accepted publickey for root from 192.0.2.10 port 50000 ssh2: ED25519 "+fp),
		journalLine(at, "Server listening on 0.0.0.0 port 22."),
		journalLine(at, "Accepted password for demo-toor from 2001:db8::1 port 50001 ssh2"),
		journalLine(at, "Failed password for demo-admin from 192.0.2.11 port 50002 ssh2"),
		// A client-chosen name that imitates the rest of the line keeps the real address.
		journalLine(at, "Failed password for invalid user evil from 198.51.100.9 port 1 ssh2 from 192.0.2.12 port 50003 ssh2"),
		`{"__REALTIME_TIMESTAMP":"` + strconv.FormatInt(at.UnixMicro(), 10) + `","MESSAGE":[70,97,105,108,101,100,32,110,111,110,101,32,102,111,114,32,105,110,118,97,108,105,100,32,117,115,101,114,32,27,255,32,102,114,111,109,32,49,57,50,46,48,46,50,46,49,51,32,112,111,114,116,32,49,32,115,115,104,50]}`,
		`not json`,
	}
	resp, raw := f.serve(t, `{"task":"auth-events","args":{"since":`+sinceArg(-time.Hour)+`}}`)
	if resp.Error != "" {
		t.Fatalf("answer = %s", raw)
	}
	var got AuthEvents
	if err := decodeStrict(resp.Result, &got); err != nil {
		t.Fatal(err)
	}
	when := at.UTC()
	want := []AuthEvent{
		{Time: when, User: "root", From: "192.0.2.10", Fingerprint: fp, Success: true, Root: true},
		{Time: when, User: "demo-toor", From: "2001:db8::1", Success: true, Root: true},
		{Time: when, User: "demo-admin", From: "192.0.2.11"},
		{Time: when, User: "evil from 198.51.100.9 port 1 ssh2", From: "192.0.2.12"},
		{Time: when, User: "??", From: "192.0.2.13"},
	}
	if got.Truncated || len(got.Events) != len(want) {
		t.Fatalf("events = %+v", got)
	}
	for i := range want {
		if got.Events[i] != want[i] {
			t.Errorf("event %d = %+v, want %+v", i, got.Events[i], want[i])
		}
	}
	for _, word := range []string{"Accepted", "Failed", "port 5000", "ED25519", "listening"} {
		if strings.Contains(raw, word) {
			t.Errorf("the answer carries %q of a raw log line: %s", word, raw)
		}
	}
	if len(f.since) != 1 || !f.since[0].Equal(testNow.Add(-time.Hour).Truncate(time.Second)) {
		t.Errorf("journal read since %v", f.since)
	}
}

func TestAuthEventsStopAtTheLimit(t *testing.T) {
	f := newFixture(t)
	for i := 0; i < maxEvents+5; i++ {
		f.lines = append(f.lines, journalLine(testNow.Add(-time.Minute), "Failed password for root from 192.0.2.1 port 1 ssh2"))
	}
	resp, _ := f.serve(t, `{"task":"auth-events","args":{"since":`+sinceArg(-time.Hour)+`}}`)
	var got AuthEvents
	if err := json.Unmarshal(resp.Result, &got); err != nil {
		t.Fatal(err)
	}
	if !got.Truncated || len(got.Events) != maxEvents {
		t.Errorf("got %d events, truncated %v", len(got.Events), got.Truncated)
	}
}

func TestSSHKeysHoldUserAndFingerprintOnly(t *testing.T) {
	f := newFixture(t)
	resp, raw := f.serve(t, `{"task":"ssh-keys"}`)
	var got SSHKeys
	if err := decodeStrict(resp.Result, &got); err != nil {
		t.Fatalf("answer %s: %v", raw, err)
	}
	if len(got.Keys) != 1 || got.Keys[0] != (SSHKey{User: "demo-admin", Fingerprint: f.keyFP}) || got.Truncated {
		t.Errorf("keys = %+v", got)
	}
	if len(got.Unreadable) != 1 || got.Unreadable[0] != "demo-link" {
		t.Errorf("unreadable = %v, want the user whose .ssh is a link", got.Unreadable)
	}
	for _, secret := range []string{f.keyBlob[:20], "demo-secret-comment", "ssh-ed25519"} {
		if strings.Contains(raw, secret) {
			t.Errorf("the answer carries %q: %s", secret, raw)
		}
	}
	if !strings.Contains(f.log.String(), "task ssh-keys: ok") {
		t.Errorf("log = %q", f.log.String())
	}
}

func TestResultAboveTheLimitFails(t *testing.T) {
	tasks["demo-big"] = func(*Helper, context.Context, json.RawMessage) (any, error) {
		return strings.Repeat("x", MaxResponseBytes), nil
	}
	t.Cleanup(func() { delete(tasks, "demo-big") })
	f := newFixture(t)
	resp, raw := f.serve(t, `{"task":"demo-big"}`)
	if resp.Error != CodeFailed || len(raw) > 100 {
		t.Errorf("answer of %d bytes, error %q", len(raw), resp.Error)
	}
}

func TestRestrictsCapabilitiesPerTaskBeforeRunning(t *testing.T) {
	f := newFixture(t)
	f.serve(t, `{"task":"auth-events","args":{"since":`+sinceArg(-time.Hour)+`}}`)
	f.serve(t, `{"task":"ssh-keys"}`)
	f.serve(t, `{"task":"run-command"}`)
	want := [][]int{nil, {unix.CAP_DAC_READ_SEARCH}}
	if !reflect.DeepEqual(f.kept, want) {
		t.Fatalf("restricted to %v, want %v", f.kept, want)
	}
}

func TestTaskDoesNotRunWhenLoweringFails(t *testing.T) {
	f := newFixture(t)
	f.capErr = errors.New("not permitted")
	resp, _ := f.serve(t, `{"task":"auth-events","args":{"since":`+sinceArg(-time.Hour)+`}}`)
	if resp.Error != CodeFailed || len(f.since) != 0 {
		t.Fatalf("error %q, journal reads %d: the task ran or did not fail", resp.Error, len(f.since))
	}
	f.helper.Restrict = nil
	if resp, _ := f.serve(t, `{"task":"ssh-keys"}`); resp.Error != CodeFailed {
		t.Fatalf("without a way to lower the capabilities the task ran: %+v", resp)
	}
}

func TestCapData(t *testing.T) {
	d := capData([]int{unix.CAP_DAC_READ_SEARCH, 33})
	want := unix.CapUserData{Effective: 1 << unix.CAP_DAC_READ_SEARCH, Permitted: 1 << unix.CAP_DAC_READ_SEARCH, Inheritable: 1 << unix.CAP_DAC_READ_SEARCH}
	if d[0] != want || d[1] != (unix.CapUserData{Effective: 2, Permitted: 2, Inheritable: 2}) {
		t.Fatalf("capData = %+v", d)
	}
	if capData(nil) != [2]unix.CapUserData{} {
		t.Fatal("no capabilities must give empty sets")
	}
}

func TestServeConnChecksTheCaller(t *testing.T) {
	cases := map[string]struct {
		uid     uint32
		peerErr error
		refused bool
	}{
		"root":            {uid: 0},
		"service user":    {uid: 990},
		"other user":      {uid: 1000, refused: true},
		"unreadable peer": {peerErr: errors.New("no credentials"), refused: true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.helper.Allowed = []uint32{990}
			f.helper.Peer = func(net.Conn) (uint32, error) { return tc.uid, tc.peerErr }
			sock := filepath.Join(t.TempDir(), "h.sock")
			ln, err := net.Listen("unix", sock)
			if err != nil {
				t.Fatal(err)
			}
			defer ln.Close()
			done := make(chan error, 1)
			go func() {
				conn, err := ln.Accept()
				if err != nil {
					done <- err
					return
				}
				defer conn.Close()
				done <- f.helper.ServeConn(context.Background(), conn)
			}()
			var resp Response
			if err := (Client{Socket: sock}).call(context.Background(), TaskSSHKeys, nil, &struct{}{}); err != nil {
				var he *Error
				if !errors.As(err, &he) {
					t.Fatal(err)
				}
				resp.Error = he.Code
			}
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			switch {
			case tc.refused && (resp.Error != CodeRefused || len(f.kept) != 0):
				t.Fatalf("answer %+v, runs %d: a refused caller got a run", resp, len(f.kept))
			case !tc.refused && len(f.kept) != 1:
				t.Fatalf("an allowed caller got %d runs", len(f.kept))
			}
			if tc.refused && !strings.Contains(f.log.String(), "refused") {
				t.Fatalf("no log line for the refusal: %q", f.log.String())
			}
		})
	}
}
