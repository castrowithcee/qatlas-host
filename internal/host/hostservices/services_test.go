package hostservices

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

// at keeps template instances out of the source as literals.
const at = "@"

func fixture(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(data), "{at}", at)
}

// fake answers systemctl and journalctl from the test data and records every call.
type fake struct {
	t      *testing.T
	calls  [][]string
	stderr string
	err    error
}

func (f *fake) exec(_ context.Context, argv []string) ([]byte, []byte, error) {
	f.calls = append(f.calls, argv)
	if f.err != nil {
		return nil, []byte(f.stderr), f.err
	}
	switch {
	case argv[1] == "list-units":
		return []byte(fixture(f.t, "list-units.txt")), nil, nil
	case argv[1] == "list-unit-files":
		return []byte(fixture(f.t, "list-unit-files.txt")), nil, nil
	case argv[1] == "show":
		return []byte(fixture(f.t, "show-web.txt")), nil, nil
	}
	return []byte("2026-01-02T03:04:05+0000 host demo-web[1]: started\n-- No entries --\n"), []byte(f.stderr), nil
}

func TestListSortsFailedFirstAndMapsStates(t *testing.T) {
	list, err := Reader{Exec: (&fake{t: t}).exec}.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, s := range list {
		got = append(got, s.Unit+" "+string(s.State)+" "+s.Boot)
	}
	want := []string{
		"demo-batch.service failed disabled", "demo-lost.service failed ", "demo-retry.service failed ",
		"cron.service running enabled", "demo-web.service running enabled", "getty" + at + "tty1.service running enabled",
		"ssh.service running enabled",
		"demo-idle.service stopped static", "demo-masked.service stopped masked",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	for _, s := range list {
		if s.Unit == "demo-web.service" && (!s.AtBoot || s.Description != "Demo web server") {
			t.Errorf("%+v", s)
		}
		if s.Unit == "demo-batch.service" && s.AtBoot {
			t.Errorf("a disabled service starts at boot: %+v", s)
		}
	}
}

func TestListMarksTheServicesOfQhost(t *testing.T) {
	units := parseUnits([]byte("qhost.service loaded active running qhost\nqhost-deploy" + at + "demo.service loaded active running d\nssh.service loaded active running s\n"))
	own := map[string]bool{}
	for _, s := range merge(units, nil) {
		own[s.Unit] = s.Own
	}
	if !own["qhost.service"] || !own["qhost-deploy"+at+"demo.service"] || own["ssh.service"] {
		t.Errorf("%v", own)
	}
}

func TestListRunsOnlyReadCommands(t *testing.T) {
	f := &fake{t: t}
	if _, err := (Reader{Exec: f.exec}).List(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, c := range f.calls {
		if c[0] != "systemctl" || (c[1] != "list-units" && c[1] != "list-unit-files") {
			t.Errorf("unexpected call %q", c)
		}
	}
}

func TestShowReadsStateAndSince(t *testing.T) {
	f := &fake{t: t}
	s, err := Reader{Exec: f.exec}.Show(context.Background(), "demo-web.service")
	if err != nil {
		t.Fatal(err)
	}
	if s.State != StateRunning || !s.AtBoot || !s.Since.Equal(time.Unix(1700000000, 0)) || s.Description != "Demo web server" {
		t.Errorf("%+v", s)
	}
	last := f.calls[len(f.calls)-1]
	if last[len(last)-2] != "--" || last[len(last)-1] != "demo-web.service" {
		t.Errorf("the unit is not a separate argument after --: %q", last)
	}
}

func TestShowRefusesAnInvalidNameBeforeAnyCommand(t *testing.T) {
	f := &fake{t: t}
	for _, name := range []string{"", "--now", "-x.service", "demo", "ssh.socket", "a b.service", "../x.service", "getty@.service", "a;b.service", "x.service\n"} {
		if _, err := (Reader{Exec: f.exec}).Show(context.Background(), name); err == nil {
			t.Errorf("%q was accepted", name)
		}
	}
	if len(f.calls) != 0 {
		t.Errorf("commands ran: %q", f.calls)
	}
	for _, ok := range []string{"nginx.service", "getty" + at + "tty1.service", `systemd-fsck@dev-disk-by\x2duuid-1.service`, "my.app_1.service"} {
		if err := ValidUnit(ok); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
}

func TestUnitPropertiesReadsSeveralUnitsOfAnyTypeUnderEveryName(t *testing.T) {
	const disk = `dev-disk-by\x2duuid-demo.device`
	var asked []string
	r := Reader{Exec: func(_ context.Context, argv []string) ([]byte, []byte, error) {
		asked = argv
		return []byte("Id=-.mount\nNames=-.mount\nActiveState=active\n\n" +
			"Id=demo.service\nNames=demo.service demo-alias.service\nActiveState=failed\n\n" +
			"Id=" + disk + "\nNames=\"dev-disk-by\\\\x2duuid-demo.device\"\nActiveState=inactive\n"), nil, nil
	}}
	got, err := r.UnitProperties(t.Context(), []string{"-.mount", "demo-alias.service", disk, "gone.target"}, "ActiveState")
	if err != nil {
		t.Fatal(err)
	}
	for unit, state := range map[string]string{"-.mount": "active", "demo.service": "failed", "demo-alias.service": "failed", disk: "inactive", "gone.target": ""} {
		if got[unit]["ActiveState"] != state {
			t.Errorf("%s: %q, want %q", unit, got[unit]["ActiveState"], state)
		}
	}
	if !strings.HasSuffix(strings.Join(asked, " "), "--property=Id,Names,ActiveState -- -.mount demo-alias.service "+disk+" gone.target") {
		t.Errorf("asked %q", asked)
	}
	for _, bad := range []string{"", "demo", "--help", "a b.service", "*.service"} {
		asked = nil
		if _, err := r.UnitProperties(t.Context(), []string{bad}, "ActiveState"); err == nil || asked != nil {
			t.Errorf("%q: %v, asked %q", bad, err, asked)
		}
	}
}

func TestLogReturnsLinesWithoutMarkers(t *testing.T) {
	f := &fake{t: t}
	lines, err := Reader{Exec: f.exec}.Log(context.Background(), "demo-web.service", 500)
	if err != nil || len(lines) != 1 || !strings.Contains(lines[0], "started") {
		t.Fatalf("%q %v", lines, err)
	}
	if got := strings.Join(f.calls[0], " "); got != "journalctl --no-pager --output=short-iso --lines=200 --unit=demo-web.service" {
		t.Errorf("%s", got)
	}
}

func TestLogWithoutGroupSaysSoInsteadOfAnEmptyLog(t *testing.T) {
	for _, msg := range []string{"No journal files were opened due to insufficient permissions.",
		"Hint: You are currently not seeing messages from other users and the system."} {
		_, err := Reader{Exec: (&fake{t: t, stderr: msg}).exec}.Log(context.Background(), "demo-web.service", 5)
		if !errors.Is(err, ErrNoJournalAccess) {
			t.Errorf("%q: %v", msg, err)
		}
	}
}

func TestLogArgsRunAsOneCommandOfQhost(t *testing.T) {
	got := strings.Join(LogArgs("demo-web.service", 0), " ")
	if got != "host service --output json --lines 20 -- demo-web.service" {
		t.Errorf("%s", got)
	}
}

func TestConsequences(t *testing.T) {
	for _, c := range []struct{ unit, verb string }{{"ssh.service", VerbStop}, {"sshd.service", VerbDisable}, {"docker.service", VerbStop}, {"docker.service", VerbDisable}} {
		if n, ok := Consequence(c.unit, c.verb); !ok || n.EN == "" || n.DE == "" {
			t.Errorf("%v: %+v", c, n)
		}
	}
	if _, ok := Consequence("demo-web.service", VerbStop); ok {
		t.Error("an ordinary service has no note")
	}
}

func TestFailedListsOnlyFailedUnitsWithTheirTime(t *testing.T) {
	var calls [][]string
	r := Reader{Exec: func(_ context.Context, argv []string) ([]byte, []byte, error) {
		calls = append(calls, argv)
		switch argv[1] {
		case "list-units":
			return []byte("demo-b.service loaded failed failed Demo B\n" +
				"demo-a.service loaded failed failed Demo A\n" +
				"demo-r.service loaded activating auto-restart Demo R\n" +
				"-bad.service loaded failed failed Not a name\n"), nil, nil
		case "show":
			if argv[len(argv)-1] == "demo-b.service" {
				return nil, []byte("gone"), errors.New("exit status 1")
			}
			return []byte("LoadState=loaded\nActiveState=failed\nSubState=failed\nDescription=Demo A\nStateChangeTimestamp=@1767225600\n"), nil, nil
		}
		t.Fatalf("unexpected call %v", argv)
		return nil, nil, nil
	}}
	got, err := r.Failed(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Unit != "demo-a.service" || got[1].Unit != "demo-b.service" {
		t.Fatalf("got %+v", got)
	}
	if !got[0].Since.Equal(time.Unix(1767225600, 0)) || got[0].State != StateFailed {
		t.Errorf("demo-a = %+v", got[0])
	}
	if !got[1].Since.IsZero() || got[1].State != StateFailed || got[1].Description != "Demo B" {
		t.Errorf("demo-b = %+v", got[1])
	}
	if strings.Join(calls[0], " ") != "systemctl list-units --type=service --state=failed --plain --no-legend --no-pager" {
		t.Errorf("first call = %v", calls[0])
	}
}

func TestFailedReportsAListError(t *testing.T) {
	r := Reader{Exec: (&fake{t: t, err: errors.New("exit status 1"), stderr: "no bus"}).exec}
	if _, err := r.Failed(context.Background()); err == nil {
		t.Error("a failing systemctl must fail")
	}
}
