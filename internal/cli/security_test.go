package cli

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/security/assess"
	"github.com/castrowithcee/qatlas-host/internal/security/firewall"
)

// useSecurityEnv replaces the host the assessment reads with an invented one: ufw blocking by default, no SSH
// server, no package manager and no tool that bans attackers, so one finding is open. root says whether it is
// checked with root.
func useSecurityEnv(t *testing.T, root bool) {
	t.Helper()
	old := securityEnv
	t.Cleanup(func() { securityEnv = old })
	files := fstest.MapFS{"etc/default/ufw": {Data: []byte("DEFAULT_INPUT_POLICY=\"DROP\"\n")}}
	run := func(context.Context, string, ...string) ([]byte, error) { return nil, errors.New("not available") }
	securityEnv = func() assess.Env {
		return assess.Env{
			Host: hostfirewall.Env{FS: files, Run: run, IsRoot: func() bool { return root }},
			Pkg:  pkgmgr.Env{FS: files, Run: run},
			Firewall: func(context.Context) firewall.Report {
				rules := firewall.RulesRead
				if !root {
					rules = firewall.RulesNeedRoot
				}
				return firewall.Report{Kind: firewall.KindUFW, Active: true, Rules: rules}
			},
			Users: func() ([]hostadmin.User, error) { return nil, nil },
			Now:   func() time.Time { return time.Date(2030, 5, 6, 7, 8, 9, 0, time.UTC) },
		}
	}
}

func TestSecurityAssessPrintsTheReportAsJSON(t *testing.T) {
	useHostFixture(t, 0)
	useSecurityEnv(t, true)
	code, out, errOut := run(t, "security", "assess", "--output", "json")
	if code != 0 || errOut != "" {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	var got struct {
		CheckedAt       string `json:"checked_at"`
		CheckedWithRoot bool   `json:"checked_with_root"`
		Score           int
		Open            assess.Counts
		Findings        []assess.Finding
		Checks          []assess.Check
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err)
	}
	if got.CheckedAt != "2030-05-06T07:08:09Z" || !got.CheckedWithRoot || got.Score != 92 || got.Open.Important != 1 ||
		len(got.Findings) != 1 || got.Findings[0].ID != "bans.none" || got.Findings[0].Fix == nil || len(got.Checks) != 10 {
		t.Fatalf("report %s", out)
	}
}

func TestSecurityAssessWithoutRootSaysWhatNeedsRoot(t *testing.T) {
	useHostFixture(t, 1000)
	useSecurityEnv(t, false)
	code, out, errOut := run(t, "security", "assess")
	if code != 0 || errOut != "" {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	for _, want := range []string{"without root", "needs-root", "sudo qhost security assess", "[important] bans.none", "92 of 100", "fix: sudo qhost host apply recipe.install fail2ban"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

func TestSecurityAssessIsForAdministrators(t *testing.T) {
	useHostFixture(t, 1001)
	useSecurityEnv(t, false)
	if code, _, _ := run(t, "security", "assess"); code == 0 {
		t.Fatal("a plain user read the assessment")
	}
}
