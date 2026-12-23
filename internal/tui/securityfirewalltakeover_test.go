package tui

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
	"github.com/castrowithcee/qatlas-host/internal/security/firewall"
)

// Invented rules of an nftables firewall: SSH and a web port let in, a counter that needs nothing, and in the
// unclear variant a jump to another chain.
const fwNftJSON = `{"kind":"nftables","control":"foreign","active":true,"rules":"read","docker_backend":"","notes":[],
"ports":[{"protocol":"tcp","address":"0.0.0.0","port":22,"origin":"host","service":"sshd","user":"root","reach":"open"}]}`

func takeoverFixture(unclear bool) hostfirewall.Takeover {
	t := hostfirewall.Takeover{Kind: "nftables", Allows: []hostfirewall.Allow{{Protocol: "tcp", Low: 22, High: 22}, {Protocol: "tcp", Low: 443, High: 443}},
		Rules: []hostfirewall.TakeoverRule{
			{Family: "both", Place: "nftables inet filter input", Existing: "tcp dport 22 accept", UFW: []string{"allow 22/tcp"}},
			{Family: "both", Place: "nftables inet filter input", Existing: "tcp dport 443 accept", UFW: []string{"allow 443/tcp"}},
			{Family: "both", Place: "nftables inet filter input", Existing: "ct state established accept", Note: "not needed: ufw does this already", Code: "policy"}}}
	if unclear {
		t.Rules = append(t.Rules, hostfirewall.TakeoverRule{Family: "both", Place: "nftables inet filter input", Existing: `jump demo-chain`, Unclear: "Qatlas Host cannot read this rule to the end", Code: "unread"})
	}
	return t
}

func takeoverModel(t *testing.T, lang i18n.Lang, unclear bool, size ...int) (*Model, *fakeRoot) {
	t.Helper()
	if size == nil {
		size = []int{wideWidth, 40}
	}
	m := newTestModel(t, lang, demoBackend(), size[0], size[1])
	m.euid = func() int { return 0 }
	f := &fakeRoot{root: true, report: `{"journal_id":"j-7","action":"firewall.takeover-setup","result":"applied","reversible":true}`}
	m.root = f.hook()
	m.sec.fw.src = func(context.Context, Backend) firewall.Report { return decodeReport(t, fwNftJSON) }
	m.sec.fw.takeSrc = func(context.Context, firewall.Report) *hostfirewall.Takeover {
		tk := takeoverFixture(unclear)
		return &tk
	}
	send(m, "tab:security/firewall")
	return m, f
}

func TestFirewallPageSetsTheRulesNextToTheUFWRules(t *testing.T) {
	m, _ := takeoverModel(t, i18n.English, false)
	s := flat(m.render())
	for _, w := range []string{"tcp dport 22 accept", "-> ufw allow 22/tcp", "-> ufw allow 443/tcp", "-> not needed: ufw blocks incoming connections by default too", "every rule can be taken over", "take over firewall"} {
		if !strings.Contains(s, w) {
			t.Errorf("the page lacks %q:\n%s", w, s)
		}
	}
}

func TestEveryTakeoverCodeHasAnEnglishAndAGermanText(t *testing.T) {
	for _, code := range hostfirewall.TakeoverCodes {
		if takeCodeEnglish[code] == "" || takeCodeGerman[code] == "" {
			t.Errorf("code %q lacks an English or a German text", code)
		}
	}
	if len(takeCodeEnglish) != len(hostfirewall.TakeoverCodes) || len(takeCodeGerman) != len(hostfirewall.TakeoverCodes) {
		t.Errorf("texts for %d and %d codes, want %d", len(takeCodeEnglish), len(takeCodeGerman), len(hostfirewall.TakeoverCodes))
	}
}

func TestTakeoverReasonsAreGermanAndAnUnknownCodeShowsTheReportText(t *testing.T) {
	m, _ := takeoverModel(t, i18n.German, true)
	s := flat(m.render())
	if !strings.Contains(s, "Qatlas Host kann diese Regel nicht bis zum Ende lesen") || strings.Contains(s, "cannot read this rule to the end") {
		t.Errorf("the reason is not German:\n%s", s)
	}
	r := hostfirewall.TakeoverRule{Code: "from-a-newer-version"}
	if got := m.takeoverText(r, "English text"); got != "English text" {
		t.Errorf("unknown code shows %q", got)
	}
}

func TestFirewallPageNamesAnUnclearRuleAndOffersNoTakeover(t *testing.T) {
	for lang, want := range map[i18n.Lang]string{i18n.English: "because it would have to guess", i18n.German: "weil es raten müsste"} {
		reason := map[i18n.Lang]string{i18n.English: "Qatlas Host cannot read this rule to the end", i18n.German: "Qatlas Host kann diese Regel nicht bis zum Ende lesen"}[lang]
		m, f := takeoverModel(t, lang, true)
		s := flat(m.render())
		for _, w := range []string{"jump demo-chain", reason, want} {
			if !strings.Contains(s, w) {
				t.Errorf("%v: the page lacks %q:\n%s", lang, w, s)
			}
		}
		send(m, "n")
		if m.modal != nil || len(f.reqs) != 0 {
			t.Errorf("%v: n asked for a takeover that would guess: %v", lang, f.reqs)
		}
	}
}

func TestFirewallTakeoverAsksTwiceEachWithADeadline(t *testing.T) {
	m, f := takeoverModel(t, i18n.English, false)
	send(m, "n")
	s := flat(m.render())
	for _, w := range []string{"step 1 of 2", "$ ufw allow 22/tcp comment 'taken over from nftables'", "$ ufw --force enable"} {
		if m.modal == nil || !strings.Contains(s, w) {
			t.Fatalf("first question lacks %q:\n%s", w, s)
		}
	}
	if askedApply(f, hostchange.ActionFirewallTakeoverSetup) {
		t.Fatalf("step 1 ran before the answer: %v", f.reqs)
	}
	send(m, "y")
	s = flat(m.render())
	if i := slices.IndexFunc(f.reqs, func(r HostRequest) bool { return slices.Contains(r.Args, hostchange.ActionFirewallTakeoverSetup) }); i < 0 ||
		!slices.Equal(f.reqs[i].Args[len(f.reqs[i].Args)-4:], []string{hostchange.ActionFirewallTakeoverSetup, "nftables", "22/tcp", "443/tcp"}) ||
		!slices.Contains(f.reqs[i].Args, "--revert-after") {
		t.Fatalf("requests %v: step 1 without its ports or deadline", f.reqs)
	}
	for _, w := range []string{"step 2 of 2", "Open another", "terminal now"} {
		if m.modal == nil || !strings.Contains(s, w) {
			t.Fatalf("second question lacks %q:\n%s", w, s)
		}
	}
	if askedApply(f, hostchange.ActionFirewallTakeoverOff) {
		t.Fatalf("step 2 ran without its own answer: %v", f.reqs)
	}
	send(m, "y")
	i := slices.IndexFunc(f.reqs, func(r HostRequest) bool { return slices.Contains(r.Args, hostchange.ActionFirewallTakeoverOff) })
	if i < 0 || !slices.Contains(f.reqs[i].Args, "--revert-after") || f.reqs[i].Args[len(f.reqs[i].Args)-1] != "nftables" {
		t.Fatalf("requests %v: no step 2 with a deadline", f.reqs)
	}
}

func TestFirewallTakeoverStopsAtNoAndNeverSendsStep2(t *testing.T) {
	m, f := takeoverModel(t, i18n.German, false)
	send(m, "n", "y", "n")
	if askedApply(f, hostchange.ActionFirewallTakeoverOff) {
		t.Fatalf("step 2 ran after no: %v", f.reqs)
	}
}

func TestTakeoverReadFromTheSudoOutput(t *testing.T) {
	tk := takeoverFixture(false)
	view, _ := json.Marshal(map[string]any{"kind": "nftables", "rules": []hostfirewall.TakeoverRule(tk.Rules), "allows": tk.Allows, "ready": true})
	out := strings.TrimSuffix(fwNftJSON, "}") + `,"takeover":` + string(view) + `}`
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, 40)
	if !m.setFirewallRead(sudoRun{out: []byte(out)}) || m.sec.fw.take == nil || !m.sec.fw.take.Ready() || len(m.sec.fw.take.Rules) != 3 {
		t.Fatalf("takeover not read: %+v", m.sec.fw.take)
	}
}

func TestGoldenSecurityFirewallTakeover(t *testing.T) {
	for _, tc := range []struct {
		name    string
		unclear bool
		steps   []string
	}{
		{"security.firewall.takeover", false, nil},
		{"security.firewall.takeover.unclear", true, nil},
		{"security.firewall.takeover.setup", false, keys("n")},
		{"security.firewall.takeover.off", false, keys("n", "y")},
	} {
		for lname, lang := range goldenLangs {
			for size, dim := range goldenFormSizes {
				t.Run(tc.name+"."+lname+"."+size, func(t *testing.T) {
					m, _ := takeoverModel(t, lang, tc.unclear, dim[0], dim[1])
					send(m, tc.steps...)
					screen := m.render()
					checkScreen(t, screen, dim[0], dim[1])
					checkGolden(t, tc.name+"."+lname+"."+size+".golden", screen+"\n")
				})
			}
		}
	}
}
