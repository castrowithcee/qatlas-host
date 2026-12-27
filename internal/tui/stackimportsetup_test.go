package tui

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/host/netshow"
	"github.com/castrowithcee/qatlas-host/internal/stackimport"
)

// setupPreview has nothing but routes and ports, one of each kind a person reads.
func setupPreview() stackimport.Preview {
	out := func(state, code, detail, command string) stackimport.Outcome {
		return stackimport.Outcome{State: state, Code: code, Why: "why", Fix: "fix", Detail: detail, Command: command}
	}
	p := importPreviewOK()
	p.Rights, p.Mounts, p.Commands, p.Images, p.Dumps, p.Warnings, p.NotChecked, p.Volumes = nil, nil, nil, nil, nil, nil, nil, nil
	p.Routes = []stackimport.Route{
		{Domain: "a.example.org", Service: "web", Cert: "acme", Outcome: stackimport.Outcome{State: stackimport.StateSetUp, Command: "not needed"}, DNS: netshow.DNSNone},
		{Domain: "b.example.org", Service: "web", Outcome: out(stackimport.StateConflict, stackimport.RouteTaken, "it leads to port 9000 of the host", "sudo qhost route add b.example.org ...")},
		{Domain: "c.example.org", Service: "web", Outcome: out(stackimport.StateNotPossible, stackimport.RouteNoProxy, "", "sudo qhost route add c.example.org ...")},
		{Domain: "d.example.org", Service: "web", Outcome: out(stackimport.StateThere, stackimport.RouteThere, "", "")},
		{Domain: "e.example.org", Service: "web", Outcome: out(stackimport.StateNotPossible, "future-code", "", "")},
	}
	p.Ports = []stackimport.Port{
		{Service: "web", Port: 8080, Reason: "demo site", Outcome: out(stackimport.StateUnchecked, stackimport.PortUnreadable, "permission denied", "not needed")},
		{Service: "web", Port: 9090, Outcome: out(stackimport.StateClosed, stackimport.PortClosed, "", "")},
	}
	return p
}

func TestStackImportShowsWhatBecomesOfRoutesAndPorts(t *testing.T) {
	for lang, want := range map[i18n.Lang][]string{
		i18n.English: {"a.example.org to the service web: is set up", "has no DNS record", "CONFLICT", "has another route on this host", "port 9000 of the host", "By hand: sudo qhost route add b.example.org", "software install traefik", "there already", "why", "To do: fix", "not checked yet", "permission denied", "stays closed"},
		i18n.German:  {"a.example.org zum Dienst web: wird eingerichtet", "hat keinen DNS-Eintrag", "KONFLIKT", "schon eine andere Route", "Von Hand: sudo qhost route add b.example.org", "software install traefik", "schon vorhanden", "noch nicht geprüft", "bleibt geschlossen"},
	} {
		m, _ := stackImportModel(t, lang, importBackend(setupPreview(), nil)())
		all := strings.Join(strings.Fields(strings.Join(m.importSetupLines(setupPreview(), 110), " ")), " ")
		for _, w := range want {
			if !strings.Contains(flat(all), w) {
				t.Errorf("%v: the preview lacks %q:\n%s", lang, w, flat(all))
			}
		}
		if strings.Contains(all, "not needed") {
			t.Errorf("%v: a command is shown for what the import does itself:\n%s", lang, all)
		}
	}
}

// Every code and state of the preview has words of its own here.
func TestEveryCodeOfTheSetupHasTexts(t *testing.T) {
	f, err := parser.ParseFile(token.NewFileSet(), "../stackimport/setup.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	ast.Inspect(f, func(node ast.Node) bool {
		v, ok := node.(*ast.ValueSpec)
		if !ok || len(v.Values) != 1 {
			return true
		}
		lit, ok := v.Values[0].(*ast.BasicLit)
		if !ok {
			return true
		}
		code, _ := strconv.Unquote(lit.Value)
		_, state := importStateTexts[code]
		_, outcome := importOutcomeTexts[code]
		if n++; !state && !outcome {
			t.Errorf("%s has no text", code)
		}
		return true
	})
	if n != len(importStateTexts)+len(importOutcomeTexts) {
		t.Errorf("%d constants, %d states, %d codes", n, len(importStateTexts), len(importOutcomeTexts))
	}
}

func TestGoldenStackImportSetup(t *testing.T) {
	goldenScreens(t, "stacks.import.setup", 60, importBackend(setupPreview(), nil), seq(keys("Q"), typed(importFile), keys("tab"), typed(importPassphrase), keys("ctrl+s"), keys("pgdown"))...)
}
