package stationquery

import (
	"context"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairclient/pairclienttest"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

const (
	statusOK  = `{"v":1,"ok":true,"result":{"version":"1.2.3","started_at":"2026-01-01T00:00:00Z"}}` + "\n"
	usageOK   = `{"v":1,"ok":true,"result":{"cpu_percent":12.5,"cores":4,"memory":{"total_bytes":100,"used_bytes":40,"available_bytes":60}}}` + "\n"
	alertsOK  = `{"v":1,"ok":true,"result":{"oom":[{"time":"2026-01-01T10:00:00Z","program":"demo","service":"demo-app.service"}]}}` + "\n"
	backupOK  = `{"v":1,"ok":true,"result":{"enabled":true,"notice":"stale","last":{"finished":"2026-01-01T03:00:00Z","result":"incomplete"}}}` + "\n"
	updatesOK = `{"v":1,"ok":true,"result":{"supported":true,"open":5,"security":2,"reboot_required":true}}` + "\n"
	refused   = `{"v":1,"ok":false,"error":{"code":"not-allowed","message":"a control station may not ask this question"}}` + "\n"
)

type fixture struct {
	host    *pairclienttest.Host
	pairing pairings.Pairing
	signer  ssh.Signer
}

// newFixture starts a fake host that answers by question and accepts the returned signer.
func newFixture(t *testing.T, answer func(question string) string) fixture {
	t.Helper()
	signer, _ := pairclienttest.NewKey(t)
	host := pairclienttest.Start(t, pairclienttest.Options{Invite: signer.PublicKey(), MaxLines: 7, Answer: func(line string) []byte {
		if strings.Contains(line, `"status"`) {
			return []byte(answer("status"))
		}
		if strings.Contains(line, `"alerts.read"`) {
			return []byte(answer("alerts"))
		}
		if strings.Contains(line, `"backup.read"`) {
			return []byte(answer("backup"))
		}
		if strings.Contains(line, `"updates.read"`) {
			return []byte(answer("updates"))
		}
		if strings.Contains(line, `"station.backup-keys"`) {
			return []byte(answer("keys"))
		}
		if strings.Contains(line, `"station.stacks"`) {
			return []byte(answer("stacks"))
		}
		return []byte(answer("usage"))
	}})
	p := pairings.Pairing{Address: host.Address, Port: host.Port, HostKeyType: host.KeyType, HostKeyFingerprint: host.Fingerprint, ID: "office", Role: "read"}
	return fixture{host: host, pairing: p, signer: signer}
}

func byQuestion(status, usage string) func(string) string {
	return func(q string) string {
		switch q {
		case "status":
			return status
		case "alerts":
			return alertsOK
		case "backup":
			return backupOK
		case "updates":
			return updatesOK
		case "keys", "stacks":
			return refused
		}
		return usage
	}
}

func (f fixture) query() Result { return Query(context.Background(), f.pairing, f.signer) }

func wantUnreachable(t *testing.T, r Result, reason Reason) {
	t.Helper()
	if r.State != StateUnreachable || r.Reason != reason || r.Version.Available || r.Usage.Available {
		t.Fatalf("result = %+v, want unreachable (%s) with nothing available", r, reason)
	}
}

func TestQueryReadsVersionAndUsage(t *testing.T) {
	f := newFixture(t, byQuestion(statusOK, usageOK))
	r := f.query()
	if r.State != StateReachable || r.CheckedAt.IsZero() || r.Version != (Reading[string]{true, "1.2.3"}) {
		t.Fatalf("result = %+v", r)
	}
	if u := r.Usage; !u.Available || u.Value.Cores != 4 || *u.Value.CPUPercent != 12.5 || u.Value.Memory.UsedBytes != 40 {
		t.Fatalf("usage = %+v", u)
	}
	if got := <-f.host.Lines; got != `{"v":1,"question":"status"}` {
		t.Fatalf("first line = %q", got)
	}
	if got := <-f.host.Lines; got != `{"v":1,"question":"usage"}` {
		t.Fatalf("second line = %q", got)
	}
	if got := <-f.host.Lines; got != `{"v":1,"question":"alerts.read"}` {
		t.Fatalf("third line = %q", got)
	}
	if got := <-f.host.Lines; got != `{"v":1,"question":"backup.read"}` {
		t.Fatalf("fourth line = %q", got)
	}
	if got := <-f.host.Lines; got != `{"v":1,"question":"updates.read"}` {
		t.Fatalf("fifth line = %q", got)
	}
	if got := <-f.host.Lines; got != `{"v":1,"question":"station.backup-keys"}` {
		t.Fatalf("sixth line = %q", got)
	}
}

func TestRefusedQuestionIsUnavailableNotUnreachable(t *testing.T) {
	r := newFixture(t, byQuestion(statusOK, refused)).query()
	if r.State != StateReachable || !r.Version.Available || r.Usage.Available {
		t.Fatalf("result = %+v", r)
	}
	r = newFixture(t, byQuestion(refused, usageOK)).query()
	if r.State != StateReachable || r.Version.Available || !r.Usage.Available {
		t.Fatalf("result = %+v", r)
	}
}

func TestQueryReadsAlerts(t *testing.T) {
	r := newFixture(t, byQuestion(statusOK, usageOK)).query()
	want := control.StationAlert{Time: time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC), Program: "demo", Service: "demo-app.service"}
	if a := r.Alerts; !a.Available || len(a.Value) != 1 || a.Value[0] != want {
		t.Fatalf("alerts = %+v", a)
	}
}

// A host of an older version does not know the question: its alerts are unavailable, and the host stays reachable.
func TestAHostThatDoesNotKnowTheAlertsQuestionIsReachableWithoutAlerts(t *testing.T) {
	r := newFixture(t, func(q string) string {
		switch q {
		case "status":
			return statusOK
		case "alerts":
			return refused
		case "backup":
			return backupOK
		case "updates":
			return updatesOK
		}
		return usageOK
	}).query()
	if r.State != StateReachable || !r.Version.Available || !r.Usage.Available || r.Alerts.Available || r.Alerts.Value != nil {
		t.Fatalf("result = %+v", r)
	}
}

func TestAlertsAreCleanedAndBounded(t *testing.T) {
	var b strings.Builder
	for i := range maxAlerts + 5 {
		if i > 0 {
			b.WriteString(",")
		}
		b.WriteString(`{"time":"2026-01-01T10:00:00Z","program":"p` + strings.Repeat("x", i) + `\u001b[31m","service":"s\u0007"}`)
	}
	alerts := `{"v":1,"ok":true,"result":{"oom":[` + b.String() + `]}}` + "\n"
	r := newFixture(t, func(q string) string {
		switch q {
		case "status":
			return statusOK
		case "alerts":
			return alerts
		case "backup":
			return backupOK
		case "updates":
			return updatesOK
		}
		return usageOK
	}).query()
	if len(r.Alerts.Value) != maxAlerts || r.Alerts.Value[0].Service != "s" || strings.ContainsAny(r.Alerts.Value[0].Program, "\x1b") {
		t.Fatalf("alerts = %+v", r.Alerts)
	}
}

func TestWrongHostKeySendsNothing(t *testing.T) {
	f := newFixture(t, byQuestion(statusOK, usageOK))
	f.pairing.HostKeyFingerprint = "SHA256:other"
	wantUnreachable(t, f.query(), ReasonHostKey)
	select {
	case l := <-f.host.Lines:
		t.Fatalf("the host got a line: %q", l)
	default:
	}
}

func TestKeyRejected(t *testing.T) {
	f := newFixture(t, byQuestion(statusOK, usageOK))
	other, _ := pairclienttest.NewKey(t)
	f.signer = other
	wantUnreachable(t, f.query(), ReasonRejected)
}

func TestNoConnection(t *testing.T) {
	f := newFixture(t, byQuestion(statusOK, usageOK))
	f.pairing.Port = 1 // nothing listens on the port 1 of the loopback address
	wantUnreachable(t, f.query(), ReasonNoConnection)
}

func TestInvalidAnswers(t *testing.T) {
	for name, status := range map[string]string{
		"oversized":     `{"v":1,"ok":true,"result":{"version":"` + strings.Repeat("a", maxAnswer) + `"}}` + "\n",
		"not json":      "hello\n",
		"unknown field": `{"v":1,"ok":true,"result":{"version":"1"},"extra":1}` + "\n",
		"wrong version": `{"v":2,"ok":true,"result":{"version":"1"}}` + "\n",
		"two lines":     statusOK + statusOK,
		"neither":       `{"v":1,"ok":true}` + "\n",
		"both":          `{"v":1,"ok":false,"result":{},"error":{"code":"x","message":"y"}}` + "\n",
	} {
		t.Run(name, func(t *testing.T) {
			wantUnreachable(t, newFixture(t, byQuestion(status, usageOK)).query(), ReasonInvalidAnswer)
		})
	}
}

func TestSilentHostTimesOut(t *testing.T) {
	f := newFixture(t, func(string) string { return "" })
	ctx, cancel := context.WithTimeout(context.Background(), testwait.Scale(300*time.Millisecond))
	defer cancel()
	wantUnreachable(t, Query(ctx, f.pairing, f.signer), ReasonTimeout)
}

func TestTextsAreCleanedAndNumbersLimited(t *testing.T) {
	status := `{"v":1,"ok":true,"result":{"version":"1.0\u001b[31m red"}}` + "\n"
	usage := `{"v":1,"ok":true,"result":{"cpu_percent":250,"cores":-3,"memory":{"total_bytes":10,"used_bytes":20,"available_bytes":0},` +
		`"filesystems":[{"mount":"/\u0007x","device":"d","type":"ext4","total_bytes":10,"used_bytes":5,"free_bytes":5},` +
		`{"mount":"/bad","device":"d","type":"ext4","total_bytes":10,"used_bytes":50,"free_bytes":0}]}}` + "\n"
	r := newFixture(t, byQuestion(status, usage)).query()
	if r.Version.Value != "1.0[31m red" {
		t.Fatalf("version = %q", r.Version.Value)
	}
	u := r.Usage.Value
	if u.CPUPercent != nil || u.Cores != 0 || u.Memory != nil || len(u.Filesystems) != 1 || u.Filesystems[0].Mount != "/x" {
		t.Fatalf("usage = %+v", u)
	}
}

func TestName(t *testing.T) {
	if got := Name(pairings.Pairing{Address: "192.0.2.1", Port: 22}); got != "192.0.2.1" {
		t.Fatal(got)
	}
	if got := Name(pairings.Pairing{Address: "192.0.2.1", Port: 2222}); got != "192.0.2.1:2222" {
		t.Fatal(got)
	}
}

func TestAHostIsAskedAsTheAccountOfTheRoleOfItsPairing(t *testing.T) {
	signer, _ := pairclienttest.NewKey(t)
	for _, c := range []struct {
		pairing, host string
		want          State
	}{{"propose", "propose", StateReachable}, {"read", "read", StateReachable}, {"", "read", StateReachable},
		{"read", "propose", StateUnreachable}, {"propose", "read", StateUnreachable}} {
		host := pairclienttest.Start(t, pairclienttest.Options{Invite: signer.PublicKey(), Role: c.host, MaxLines: 7, Answer: func(line string) []byte {
			switch {
			case strings.Contains(line, `"status"`):
				return []byte(statusOK)
			case strings.Contains(line, `"alerts.read"`):
				return []byte(alertsOK)
			case strings.Contains(line, `"backup.read"`):
				return []byte(backupOK)
			case strings.Contains(line, `"updates.read"`):
				return []byte(updatesOK)
			}
			return []byte(usageOK)
		}})
		res := Query(context.Background(), pairings.Pairing{Address: host.Address, Port: host.Port, HostKeyType: host.KeyType,
			HostKeyFingerprint: host.Fingerprint, ID: "office", Role: c.pairing}, signer)
		if res.State != c.want || (c.want == StateUnreachable && res.Reason != ReasonRejected) {
			t.Errorf("%+v: %+v", c, res)
		}
	}
}

func TestQueryReadsTheLastBackupAndTheOpenUpdates(t *testing.T) {
	r := newFixture(t, byQuestion(statusOK, usageOK)).query()
	wantAt := time.Date(2026, 1, 1, 3, 0, 0, 0, time.UTC)
	if b := r.LastBackup; !b.Available || !b.Value.Enabled || b.Value.Notice != control.BackupNoticeStale ||
		b.Value.Last == nil || b.Value.Last.Result != control.StationBackupIncomplete || !b.Value.Last.Finished.Equal(wantAt) {
		t.Fatalf("last backup = %+v", b)
	}
	if u := r.OpenUpdates; !u.Available || !u.Value.Supported || u.Value.Open != 5 || u.Value.Security != 2 || !u.Value.RebootRequired {
		t.Fatalf("open updates = %+v", u)
	}
}

// An older host refuses the questions: they are unavailable and the host stays reachable. A value out of bounds
// leaves only its own reading out.
func TestTheNewReadingsAreUnavailableWhenRefusedOrNotPlausible(t *testing.T) {
	ok := func(res string) string { return `{"v":1,"ok":true,"result":` + res + `}` + "\n" }
	for name, c := range map[string]struct{ backup, updates string }{
		"refused":        {refused, refused},
		"unknown words":  {ok(`{"enabled":true,"last":{"finished":"2026-01-01T03:00:00Z","result":"great"}}`), ok(`{"supported":true,"open":1,"security":2}`)},
		"unknown notice": {ok(`{"enabled":true,"notice":"odd"}`), ok(`{"supported":true,"open":-1}`)},
		"no time":        {ok(`{"enabled":true,"last":{"result":"ok"}}`), ok(`{"supported":false,"open":3}`)},
		"huge count":     {ok(`{"enabled":false}`), ok(`{"supported":true,"open":99999999999}`)},
	} {
		r := newFixture(t, func(q string) string {
			switch q {
			case "status":
				return statusOK
			case "backup":
				return c.backup
			case "updates":
				return c.updates
			case "alerts":
				return alertsOK
			}
			return usageOK
		}).query()
		if r.State != StateReachable || !r.Version.Available || !r.Alerts.Available {
			t.Errorf("%s: result = %+v", name, r)
		}
		if name == "huge count" {
			if !r.LastBackup.Available || r.OpenUpdates.Available {
				t.Errorf("%s: %+v", name, r)
			}
			continue
		}
		if r.LastBackup.Available || r.OpenUpdates.Available {
			t.Errorf("%s: readings available: %+v", name, r)
		}
	}
}

// The display name of a host is content of another host: a valid name is taken, an invalid one counts as none, and a
// host of an earlier release without the field stays readable.
func TestQueryReadsDisplayNameOnlyWhenValid(t *testing.T) {
	cases := []struct{ name, field, want string }{
		{"valid", `"display_name":"Shop production"`, "Shop production"},
		{"padded", `"display_name":"  Shop  "`, "Shop"},
		{"control", `"display_name":"Shop\u001b[31m"`, ""},
		{"bidi", `"display_name":"Shop\u202eprod"`, ""},
		{"too long", `"display_name":"` + strings.Repeat("x", 65) + `"`, ""},
		{"empty", `"display_name":""`, ""},
		{"earlier release", `"started_at":"2026-01-01T00:00:00Z"`, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			status := `{"v":1,"ok":true,"result":{"version":"1.2.3",` + c.field + `}}` + "\n"
			r := newFixture(t, byQuestion(status, usageOK)).query()
			if r.State != StateReachable || !r.Version.Available || r.DisplayName != c.want {
				t.Fatalf("result = %+v, want name %q", r, c.want)
			}
		})
	}
}
