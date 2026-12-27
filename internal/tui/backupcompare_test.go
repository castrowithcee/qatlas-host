package tui

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/backupcompare"
	"github.com/castrowithcee/qatlas-host/internal/hostdescription"
)

// compareRows are the answer of the comparison of an invented snapshot of a larger server with this one.
var compareRows = []compareRow{
	{Kind: "summary", Status: "other-server", Text: "possible conflicts: 1, notes: 1, origin: other-server"},
	{Kind: "finding", Topic: "memory", Status: "possible-conflict", ID: "memory", Values: `["9.2 GiB","90","4.0 GiB"]`,
		Text: "Peak memory was 9.2 GiB in 90 days, this server has 4.0 GiB: it may not be enough.", Advice: "Add memory or swap, or start fewer stacks at the same time."},
	{Kind: "finding", Topic: "origin", Status: "info", ID: "origin-other", Text: "The snapshot comes from another server, so a restore to the old place leaves out the parts of /etc that belong to that server."},
	{Kind: "fit", Status: "fits", Text: "disk /: up to 3.0 GiB saved, 80.0 GiB free"},
	{Kind: "plan", Topic: "Network configuration (/etc)", Status: "skip (fixed)", Selected: "no", ID: "etc-network", Text: "it holds the addresses and the MAC of the network of the old server"},
	{Kind: "plan", Topic: "Cron jobs and timers of accounts", Status: "take", Selected: "yes", ID: "cron", Text: "account by account"},
	{Kind: "plan", Topic: "Host name", Status: "skip", Selected: "no", ID: "hostname", Text: "the name of this server stays unless you want the old one"},
}

var compareReport = func() string {
	b, _ := json.Marshal(compareRows)
	return string(b)
}()

func compareSheet(t *testing.T, lang i18n.Lang, report string) (*Model, *fakeRoot) {
	t.Helper()
	m, f := regularModel(t, lang, wideWidth, 50, regularOn())
	f.report = report
	send(m, "P")
	return m, f
}

func TestBackupCompareAsksThenShowsFindingsAndPlan(t *testing.T) {
	m, f := compareSheet(t, i18n.English, compareReport)
	if screen := flat(m.render()); !strings.Contains(screen, "Compare the snapshot a1b2c3d4 of the target disk") ||
		!strings.Contains(screen, "sudo qhost backup compare") {
		t.Fatalf("no question:\n%s", screen)
	}
	send(m, "y")
	if args := f.lastArgs(t); !slices.Equal(args[len(args)-2:], []string{"disk", "a1b2c3d4"}) || !slices.Contains(args, "compare") {
		t.Fatalf("arguments %q", args)
	}
	screen := flat(m.render())
	for _, want := range []string{"Possible conflicts: 1, notes: 1. No finding stops a restore", "Possible conflict: Peak memory was 9.2 GiB",
		"What you can do: Add memory or swap", "Note: The snapshot comes from another server", "disk /: up to 3.0 GiB saved",
		"[x] Cron jobs and timers of accounts: take over, because account by account",
		"[ ] Network configuration (/etc): leave out, because it holds the addresses", "(fixed)", "[ ] Host name: leave out"} {
		if !strings.Contains(screen, want) {
			t.Errorf("the sheet lacks %q:\n%s", want, screen)
		}
	}
}

func TestBackupCompareInGermanWordsTheRulesAndTheParts(t *testing.T) {
	m, _ := compareSheet(t, i18n.German, compareReport)
	send(m, "y")
	screen := flat(m.render())
	for _, want := range []string{"Möglicher Konflikt: Der Spitzenverbrauch an Speicher war 9.2 GiB in 90 Tagen, dieser Server hat 4.0 GiB",
		"Was du tun kannst: Füge Speicher oder Swap hinzu", "Hinweis: Der Stand stammt von einem anderen Server",
		"[x] Cron-Jobs und Timer der Konten: übernehmen, weil Konto für Konto", "[ ] Netzwerkeinrichtung (/etc): auslassen, weil sie enthält", "(fest)"} {
		if !strings.Contains(screen, want) {
			t.Errorf("the sheet lacks %q:\n%s", want, screen)
		}
	}
}

func TestBackupCompareChoosesOnlyWhatTheAdminMayTurnAndChangesNothing(t *testing.T) {
	m, f := compareSheet(t, i18n.English, compareReport)
	send(m, "y")
	before := len(f.reqs)
	send(m, "c")
	if m.set.form == nil || m.set.form.kind != formBackupCompare {
		t.Fatalf("no form:\n%s", m.render())
	}
	screen := flat(m.render())
	if strings.Contains(screen, "Network configuration") || !strings.Contains(screen, "Host name") {
		t.Fatalf("the form lists a part that cannot be turned or lacks one that can:\n%s", screen)
	}
	send(m, "space") // turns the first part, Cron jobs, off
	send(m, "ctrl+s")
	if m.set.form != nil || !strings.Contains(flat(m.render()), "[ ] Cron jobs and timers of accounts: take over") {
		t.Fatalf("the choice did not reach the sheet:\n%s", m.render())
	}
	if len(f.reqs) != before {
		t.Fatalf("the choice ran a command: %d requests", len(f.reqs)-before)
	}
}

func TestBackupCompareSaysWhyItFailed(t *testing.T) {
	m, _ := compareSheet(t, i18n.English, "not json")
	send(m, "y")
	if screen := flat(m.render()); !strings.Contains(screen, "could not be compared") {
		t.Fatalf("no failure:\n%s", screen)
	}
}

func TestBackupCompareNeedsASnapshot(t *testing.T) {
	m, _ := regularModel(t, i18n.English, wideWidth, 40, regularOn())
	m.bk.reg.res.Snapshots = nil
	m.bk.reg.list = nil
	send(m, "P")
	if m.modal != nil {
		t.Fatalf("a comparison was offered without a snapshot:\n%s", m.render())
	}
}

// TestBackupCompareGermanKnowsWhatTheComparisonReports holds the German words to the comparison itself: every part has
// a name and a reason, and no finding of a large old server falls back to English or to a broken template.
func TestBackupCompareGermanKnowsWhatTheComparisonReports(t *testing.T) {
	m, _ := compareSheet(t, i18n.German, compareReport)
	here := hostdescription.Description{System: hostdescription.System{Architecture: "arm64", OriginID: "bb",
		Distribution: &hostdescription.Distribution{ID: "fedora", Version: "40"}}, Software: hostdescription.Software{PackageManager: "dnf"}}
	old := hostdescription.Description{Format: hostdescription.Format, System: hostdescription.System{Architecture: "amd64", OriginID: "aa",
		Distribution: &hostdescription.Distribution{ID: "debian", Version: "12"}}, Software: hostdescription.Software{PackageManager: "apt",
		Engines: []hostdescription.Engine{{ID: "system", Version: "27.1.0"}}}, Network: hostdescription.Network{Firewall: &hostdescription.Firewall{Tool: "ufw"}}}
	other, nft := here, here
	other.Network.Firewall = &hostdescription.Firewall{Tool: "firewalld"}
	nft.Network.Firewall = &hostdescription.Firewall{Tool: "nftables"}
	for _, in := range []backupcompare.Input{{Here: here}, {Old: &old, Here: here}, {Old: &old, Here: other}, {Old: &old, Here: nft}} {
		report := backupcompare.Compare(in)
		for _, p := range report.Plan {
			if _, ok := comparePartNames[p.ID]; !ok && !strings.HasPrefix(p.ID, "stack:") {
				t.Errorf("part %s has no German name", p.ID)
			}
			if de := m.planReason(p.Reason); de == p.Reason {
				t.Errorf("the reason of %s stays English: %q", p.ID, p.Reason)
			}
		}
		for _, f := range report.Findings {
			vals, _ := json.Marshal(f.Values)
			text, advice := m.findingWords(compareRow{ID: f.Rule, Text: f.Text, Advice: f.Advice, Values: string(vals)})
			if text == f.Text || strings.Contains(text+advice, "%!") {
				t.Errorf("the finding %s is not worded in German: %q %q", f.Rule, text, advice)
			}
		}
	}
}
