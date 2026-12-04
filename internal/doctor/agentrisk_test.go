package doctor

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	kit "github.com/castrowithcee/qatlas-kit/doctor"
)

const riskPasswd = "root:x:0:0:root:/root:/bin/sh\nalice:x:1001:1001::/home/alice:/bin/sh\nbob:x:1002:1002::/home/bob:/bin/sh\n" +
	"carol:x:1003:1003::/home/carol:/bin/sh\ndave:x:1004:1004::/home/dave:/bin/sh\nerin:x:1005:1005::/home/erin:/bin/sh\n"

// riskGroups: alice, bob, carol, dave, erin and -mallory are administrators; dave is also in docker; frank only has sudo.
const riskGroups = "root:x:0:\nsudo:x:27:alice,bob,carol,dave,erin,-mallory,frank\nqhost:x:990:alice,bob,carol,dave,erin,-mallory\ndocker:x:998:dave\n"

const (
	ruleNoPass     = "Matching Defaults entries for u on h:\n    env_reset\n\nUser u may run the following commands on h:\n    (ALL : ALL) ALL\n    (ALL) NOPASSWD: ALL\n"
	ruleWithPass   = "User u may run the following commands on h:\n    (ALL : ALL) ALL\n"
	ruleRestricted = "User u may run the following commands on h:\n    (ALL : ALL) ALL\n    (root) NOPASSWD: /usr/bin/apt update\n"
)

// fakeSudo answers by the account after -U (or the own account), records every call and never runs a real sudo.
type fakeSudo struct {
	answers map[string]string
	fail    map[string]bool
	calls   [][]string
}

func (s *fakeSudo) run(_ context.Context, args ...string) ([]byte, error) {
	s.calls = append(s.calls, args)
	name := "alice" // the own account in the tests without root
	if i := slices.Index(args, "-U"); i >= 0 {
		name = args[i+1]
	}
	if s.fail[name] {
		return []byte("sudo: a password is required"), errors.New("exit status 1")
	}
	return []byte(s.answers[name]), nil
}

func riskFixture(t *testing.T, root bool) (*fixture, *fakeSudo) {
	t.Helper()
	f := newFixture(t)
	f.root0 = root
	f.write("/etc/passwd", []byte(riskPasswd), 0o644)
	f.write("/etc/group", []byte(riskGroups), 0o644)
	s := &fakeSudo{
		answers: map[string]string{"alice": ruleNoPass, "bob": ruleWithPass, "carol": ruleRestricted, "dave": ruleWithPass, "erin": ruleWithPass},
		fail:    map[string]bool{"erin": true},
	}
	f.env.Sudo = s.run
	f.env.CurrentUser = func() string { return "alice" }
	return f, s
}

func TestAgentRiskAsRoot(t *testing.T) {
	f, s := riskFixture(t, true)
	r := f.run()
	got := severities(r)
	want := map[string]kit.Severity{
		"agent-risk.alice": kit.SeverityWarning, "agent-risk.carol": kit.SeverityInfo, "agent-risk.dave": kit.SeverityWarning,
		"agent-risk.erin": kit.SeverityUnchecked, "agent-risk.timestamp": kit.SeverityInfo,
	}
	for id, sev := range want {
		if got[id] != sev {
			t.Errorf("%s is %q, want %q", id, got[id], sev)
		}
	}
	for _, id := range []string{"agent-risk.bob", "agent-risk.frank"} {
		if _, ok := got[id]; ok {
			t.Errorf("%s has a finding", id)
		}
	}
	checkRiskTexts(t, r)
	checkRiskQueries(t, s, r)
}

func checkRiskTexts(t *testing.T, r kit.Report) {
	t.Helper()
	if x, _ := r.Find("agent-risk.carol"); !strings.Contains(x.Cause, "/usr/bin/apt update") {
		t.Errorf("the restricted rule is not named: %q", x.Cause)
	}
	if x, _ := r.Find("agent-risk.dave"); !strings.Contains(x.Cause, "docker") || strings.Contains(x.Cause, "without a password") {
		t.Errorf("dave: %q", x.Cause)
	}
	if x, _ := r.Find("agent-risk.alice"); !strings.Contains(x.NextStep, "sudo with a password") {
		t.Errorf("no advice: %q", x.NextStep)
	}
}

// checkRiskQueries: every query is sudo -n -l -U <account> with the name as one argument; the name that reads as an
// option is not passed.
func checkRiskQueries(t *testing.T, s *fakeSudo, r kit.Report) {
	t.Helper()
	asked := map[string]bool{}
	for _, c := range s.calls {
		if len(c) != 4 || !slices.Equal(c[:3], []string{"-n", "-l", "-U"}) || strings.HasPrefix(c[3], "-") {
			t.Errorf("sudo called with %q", c)
		}
		asked[c[3]] = true
	}
	if len(asked) != 5 || asked["frank"] {
		t.Errorf("accounts asked: %v", asked)
	}
	if x, ok := r.Find("agent-risk.mallory"); !ok || x.Severity != kit.SeverityUnchecked {
		t.Errorf("unsafe name: %+v", x)
	}
}

func TestAgentRiskWithoutRootAsksOnlyForTheOwnAccount(t *testing.T) {
	f, s := riskFixture(t, false)
	r := f.run()
	if len(s.calls) != 1 || !slices.Equal(s.calls[0], []string{"-n", "-l"}) {
		t.Fatalf("sudo called with %q", s.calls)
	}
	got := severities(r)
	if got["agent-risk.alice"] != kit.SeverityWarning || got["agent-risk.bob"] != kit.SeverityUnchecked || got["agent-risk.carol"] != kit.SeverityUnchecked {
		t.Errorf("findings %v", got)
	}
	// The group database needs no root, so docker is seen for an account whose rules are not.
	if x, _ := r.Find("agent-risk.dave"); x.Severity != kit.SeverityWarning || !strings.Contains(x.Cause, "docker") {
		t.Errorf("dave: %+v", x)
	}
}

func TestAgentRiskUncheckedWithoutSudoGroup(t *testing.T) {
	f, s := riskFixture(t, true)
	f.write("/etc/group", []byte("root:x:0:\nqhost:x:990:alice\n"), 0o644)
	x := f.want("agent-risk", kit.SeverityUnchecked)
	if x.Reason == "" || len(s.calls) != 0 {
		t.Errorf("%+v, %d calls", x, len(s.calls))
	}
}

func TestParseSudo(t *testing.T) {
	cases := []struct {
		name, out  string
		full, any  bool
		restricted []string
	}{
		{"no password for all", "    (ALL) NOPASSWD: ALL\n", true, true, nil},
		{"all as all", "    (ALL : ALL) NOPASSWD: ALL\n", true, true, nil},
		{"more tags", "    (ALL : ALL) NOPASSWD: SETENV: ALL\n", true, true, nil},
		{"password again", "    (ALL) NOPASSWD: /bin/ls, PASSWD: ALL\n", false, true, []string{"(ALL) /bin/ls"}},
		{"all after a list", "    (root) NOPASSWD: /bin/ls, ALL\n", true, true, []string{"(root) /bin/ls"}},
		{"as another user", "    (operator) NOPASSWD: ALL\n", false, true, []string{"(operator) ALL"}},
		{"authenticate off", "Matching Defaults entries for u on h:\n    env_reset, !authenticate\n\nUser u may run:\n    (ALL : ALL) ALL\n", true, true, nil},
		{"password", "    (ALL : ALL) ALL\n", false, true, nil},
		{"no rules", "User u is not allowed to run sudo on h.\n", false, false, nil},
	}
	for _, c := range cases {
		got := parseSudo(c.out)
		if got.full != c.full || got.any != c.any || !slices.Equal(got.restricted, c.restricted) {
			t.Errorf("%s: %+v", c.name, got)
		}
	}
}
