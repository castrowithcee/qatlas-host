package tui

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

// fakeAnomalies is a host service that answers the read of the security watch.
type fakeAnomalies struct {
	*fakeHostProposals
	res   control.HostSecurityResult
	err   error
	reads int
}

func (f *fakeAnomalies) Anomalies(context.Context) (control.HostSecurityResult, error) {
	f.reads++
	return f.res, f.err
}

func demoAnomalies(t *testing.T) *fakeAnomalies {
	t.Helper()
	return &fakeAnomalies{fakeHostProposals: demoHostProposals(t), res: control.HostSecurityResult{
		Reaction: &control.HostReactionSetting{BlockSeconds: 3600}, Anomalies: []control.HostAnomaly{
			{ID: 3, Time: at(30, 9, 5), Kind: "login-failures", Address: "203.0.113.9", Count: 12},
			{ID: 2, Time: at(30, 8, 40), Kind: "login-new-origin", User: "ben", Address: "198.51.100.7"},
			{ID: 1, Time: at(29, 17, 2), Kind: "port-opened", Detail: "tcp/8443"},
			{ID: 0, Time: at(28, 7, 30), Kind: "login-new-origin", User: "alice", Address: "192.0.2.44", Known: true}}}}
}

func anomaliesModel(t *testing.T, lang i18n.Lang, euid int, h *fakeAnomalies) (*Model, *fakeRoot) {
	t.Helper()
	m := newTestModel(t, lang, demoBackend(), wideWidth, 40)
	m.euid = func() int { return euid }
	f := &fakeRoot{report: `{"address":"198.51.100.7","changed":true}`, root: euid == 0}
	m.root = f.hook()
	m.hostProps = h
	send(m, "tab:security/anomalies")
	return m, f
}

func TestAnomaliesPageReadsWithoutRootAndSaysWhatHappenedInPlainWords(t *testing.T) {
	h := demoAnomalies(t)
	m, f := anomaliesModel(t, i18n.English, 1000, h)
	if h.reads != 1 || len(f.reqs) != 0 || m.modal != nil {
		t.Fatalf("reads %d, requests %v: the page must read on its own without sudo", h.reads, f.reqs)
	}
	screen := flat(m.render())
	for _, w := range []string{"many failed logins", "12 attempts", "login from a new place", "198.51.100.7", "new open port", "tcp/8443", "KNOWN PLACE"} {
		if !strings.Contains(screen, w) {
			t.Errorf("the page lacks %q:\n%s", w, screen)
		}
	}
}

func TestAnomaliesPageSaysWhenNothingWasFound(t *testing.T) {
	h := demoAnomalies(t)
	h.res = control.HostSecurityResult{}
	m, _ := anomaliesModel(t, i18n.German, 1000, h)
	if screen := flat(m.render()); !strings.Contains(screen, "Nichts Auffälliges gefunden.") {
		t.Fatalf("no empty state:\n%s", screen)
	}
}

func TestAnomaliesPageSaysWhenTheServiceIsNotReachable(t *testing.T) {
	h := demoAnomalies(t)
	h.err = client.ErrNotRunning
	m, _ := anomaliesModel(t, i18n.English, 1000, h)
	if screen := flat(m.render()); !strings.Contains(screen, "The host service is not running") {
		t.Fatalf("no message:\n%s", screen)
	}
	h.err = control.NewError(control.CodeNotAdmin, "not an administrator")
	send(m, "R")
	if screen := flat(m.render()); !strings.Contains(screen, "reserved for administrators") {
		t.Fatalf("no message for a person without the right:\n%s", screen)
	}
}

func TestAnomaliesMarkKnownAsksWithTheExactCommandThenReads(t *testing.T) {
	h := demoAnomalies(t)
	m, f := anomaliesModel(t, i18n.English, 1000, h)
	send(m, "down", "down") // the first down enters the list; the first row is the failed logins, the second the new origin
	send(m, "M")
	if m.modal == nil || !strings.Contains(flat(m.render()), "$ sudo qhost host security known 198.51.100.7 --output json") || len(f.reqs) != 0 {
		t.Fatalf("no question with the exact command:\n%s", m.render())
	}
	send(m, "y")
	want := []string{"host", "security", "known", "198.51.100.7", "--output", "json"}
	if !slices.ContainsFunc(f.reqs, func(r HostRequest) bool { return slices.Equal(r.Args, want) }) {
		t.Fatalf("requests %v, want one with %q", f.reqs, want)
	}
	if h.reads != 2 || !strings.Contains(flat(m.render()), "198.51.100.7 is a known place now.") {
		t.Fatalf("reads %d, the page was not read again or says nothing:\n%s", h.reads, m.render())
	}
}

func TestAnomaliesMarkKnownIsNotOfferedForKnownOrAddresslessRows(t *testing.T) {
	m, f := anomaliesModel(t, i18n.English, 1000, demoAnomalies(t))
	send(m, "down", "down", "down", "M") // the open port has no origin
	if m.modal != nil || len(f.reqs) != 0 {
		t.Fatalf("a question for a row without an origin:\n%s", m.render())
	}
	send(m, "down", "M") // the origin is known already
	if m.modal != nil || len(f.reqs) != 0 {
		t.Fatalf("a question for a known origin:\n%s", m.render())
	}
}

func TestGoldenSecurityAnomalies(t *testing.T) {
	for name, lang := range goldenLangs {
		for size, dim := range goldenFormSizes {
			t.Run(name+"."+size, func(t *testing.T) {
				m := newTestModel(t, lang, demoBackend(), dim[0], dim[1])
				m.euid = func() int { return 1000 }
				m.hostProps = demoAnomalies(t)
				send(m, "tab:security/anomalies", "down")
				screen := m.render()
				checkScreen(t, screen, dim[0], dim[1])
				checkGolden(t, "security.anomalies."+name+"."+size+".golden", screen+"\n")
			})
		}
	}
}
