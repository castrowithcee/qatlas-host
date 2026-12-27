package roothelper

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/loginsession"
)

func authLine(at time.Time, pid int, message string) string {
	data, _ := json.Marshal(map[string]any{"__REALTIME_TIMESTAMP": strconv.FormatInt(at.UnixMicro(), 10), "_PID": strconv.Itoa(pid), "MESSAGE": message})
	return string(data)
}

func TestASuccessfulLoginCarriesItsSession(t *testing.T) {
	at := testNow.Add(-time.Minute)
	accepted := "Accepted password for demo-admin from 192.0.2.10 port 50000 ssh2"
	good := loginsession.Session{ID: "42", User: "demo-admin", UID: 1000, Start: at.Add(30 * time.Millisecond), Leader: 700, Class: "user", State: "active", Remote: true, RemoteHost: "192.0.2.10"}
	with := func(change func(s *loginsession.Session)) []loginsession.Session {
		s := good
		change(&s)
		return []loginsession.Session{{ID: "7", User: "demo-admin", Start: at.Add(-time.Hour), Leader: 600, Class: "user"}, s}
	}
	for name, c := range map[string]struct {
		line     string
		sessions []loginsession.Session
		want     string
	}{
		"the leader wrote the line":   {accepted, with(func(*loginsession.Session) {}), "42"},
		"the host by its name":        {accepted, with(func(s *loginsession.Session) { s.RemoteHost = "client.example" }), "42"},
		"the address mapped to IPv6":  {accepted, with(func(s *loginsession.Session) { s.RemoteHost = "::ffff:192.0.2.10" }), "42"},
		"another process":             {accepted, with(func(s *loginsession.Session) { s.Leader = 701 }), ""},
		"another user":                {accepted, with(func(s *loginsession.Session) { s.User = "demo-link" }), ""},
		"another address":             {accepted, with(func(s *loginsession.Session) { s.RemoteHost = "192.0.2.11" }), ""},
		"the same PID an hour later":  {accepted, with(func(s *loginsession.Session) { s.Start = at.Add(time.Hour) }), ""},
		"the same PID an hour before": {accepted, with(func(s *loginsession.Session) { s.Start = at.Add(-time.Hour) }), ""},
		"the manager of the user":     {accepted, with(func(s *loginsession.Session) { s.Class = "manager" }), ""},
		"two that fit":                {accepted, append(with(func(*loginsession.Session) {}), good), ""},
		"over":                        {accepted, nil, ""},
		"a failed login":              {"Failed password for demo-admin from 192.0.2.10 port 50000 ssh2", with(func(*loginsession.Session) {}), ""},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.lines = []string{authLine(at, 700, c.line)}
			f.helper.Sessions = func(context.Context) ([]loginsession.Session, error) { return c.sessions, nil }
			ev := onlyEvent(t, f)
			if ev.Session != c.want || ev.SessionStart.IsZero() != (c.want == "") || c.want != "" && !ev.SessionStart.Equal(good.Start) {
				t.Fatalf("session %q from %v", ev.Session, ev.SessionStart)
			}
		})
	}
}

func onlyEvent(t *testing.T, f *fixture) AuthEvent {
	t.Helper()
	resp, raw := f.serve(t, `{"task":"auth-events","args":{"since":`+sinceArg(-time.Hour)+`}}`)
	var got AuthEvents
	if resp.Error != "" || decodeStrict(resp.Result, &got) != nil || len(got.Events) != 1 {
		t.Fatalf("answer = %s", raw)
	}
	return got.Events[0]
}

func TestLoginsAreReadWithoutLogind(t *testing.T) {
	f := newFixture(t)
	f.lines = []string{authLine(testNow.Add(-time.Minute), 700, "Accepted password for demo-admin from 192.0.2.10 port 50000 ssh2")}
	f.helper.Sessions = func(context.Context) ([]loginsession.Session, error) { return nil, errors.New("no bus") }
	if ev := onlyEvent(t, f); ev.User != "demo-admin" || ev.Session != "" {
		t.Fatalf("%+v", ev)
	}
	if !strings.Contains(f.log.String(), "without their sessions") {
		t.Errorf("log %q", f.log.String())
	}
}

func TestTheJournalIsAskedForTheProcessOfALogin(t *testing.T) {
	if !slices.Contains(journalArgs(testNow), "--output-fields=MESSAGE,_PID") || !slices.Contains(kernelJournalArgs(testNow), "--output-fields=MESSAGE") {
		t.Fatalf("%v %v", journalArgs(testNow), kernelJournalArgs(testNow))
	}
}

// Logins is for the parts of qhost that run as root themselves: it sees every login and gives those taken their session.
func TestLoginsKeepsTheTakenOnesWithTheirSession(t *testing.T) {
	f := newFixture(t)
	at := testNow.Add(-time.Minute)
	for i := range maxEvents + 1 {
		f.lines = append(f.lines, authLine(at.Add(-time.Hour), 600+i, "Failed password for demo-admin from 192.0.2.10 port 50000 ssh2"))
	}
	f.lines = append(f.lines, authLine(at, 700, "Accepted password for demo-admin from 192.0.2.10 port 50000 ssh2"))
	f.helper.Sessions = func(context.Context) ([]loginsession.Session, error) {
		return []loginsession.Session{{ID: "42", User: "demo-admin", Start: at.Add(time.Second), Leader: 700, Class: "user"}}, nil
	}
	seen := 0
	got, err := f.helper.Logins(t.Context(), at.Add(-24*time.Hour), func(e AuthEvent) bool { seen++; return e.Success })
	if err != nil || seen != maxEvents+2 || len(got) != 1 || got[0].Session != "42" {
		t.Fatalf("saw %d, took %+v, %v", seen, got, err)
	}
	if _, err := f.helper.Logins(t.Context(), at.Add(-24*time.Hour), func(AuthEvent) bool { return true }); err == nil {
		t.Error("a list that ends early is no error")
	}
}
