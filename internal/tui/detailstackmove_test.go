package tui

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The move check answers of the fake backends by backend; the fake struct stays as it is.
var fakeMoveChecks = struct {
	sync.Mutex
	res map[*fakeBackend]control.StackMoveCheckResult
	err map[*fakeBackend]error
}{res: map[*fakeBackend]control.StackMoveCheckResult{}, err: map[*fakeBackend]error{}}

func (f *fakeBackend) StackMoveCheck(_ context.Context, stack string) (control.StackMoveCheckResult, error) {
	fakeMoveChecks.Lock()
	defer fakeMoveChecks.Unlock()
	if err := fakeMoveChecks.err[f]; err != nil {
		return control.StackMoveCheckResult{}, err
	}
	res := fakeMoveChecks.res[f]
	res.Stack = stack
	return res, nil
}

func moveCheckBackend(res control.StackMoveCheckResult, err error) func() *fakeBackend {
	return func() *fakeBackend {
		b := demoBackend()
		fakeMoveChecks.Lock()
		fakeMoveChecks.res[b], fakeMoveChecks.err[b] = res, err
		fakeMoveChecks.Unlock()
		return b
	}
}

var moveCheckFull = control.StackMoveCheckResult{
	Engine: control.EngineSystem,
	Blocks: []control.StackMoveIssue{
		{Code: control.StackMoveRootStack, Reason: "the stack is the whole folder", Fix: "Import it as a new source.", Condition: control.StackMoveIntoExisting},
		{Code: control.StackMoveOutsideBind, Reason: "a bind mount keeps its data outside", Fix: "Move the data.", Items: []string{"db: /srv/db-data"}},
	},
	Warnings: []control.StackMoveIssue{{Code: control.StackMoveWebhook, Reason: "a webhook calls this stack", Fix: "Add a webhook.", Items: []string{"hook-1"}}},
	Routes:   []control.StackMoveRoute{{Domain: "demo.example.org", Service: "web"}},
	Ports: []control.StackMovePort{{Service: "web", Port: 8080, Open: true, Reason: "demo site"},
		{Service: "web", Port: 8443}},
	Images: []control.StackMoveImage{{Image: "demo/web:1.2", Architecture: "amd64"}, {Image: "demo/db:9"}},
	NotChecked: []control.StackMoveUnchecked{{What: "unresolved-paths", Reason: "a path depends on a variable without value: ${DATA}/db", Blocker: true},
		{What: "firewall", Reason: "the list of firewall ports could not be read or the host has none"}},
}

func TestGoldenDetailMoveCheck(t *testing.T) {
	goldenScreens(t, "detail.movecheck", detailRows, moveCheckBackend(moveCheckFull, nil), "enter", "X")
}

// The sheet says the verdict first, then blocks, warnings, what goes along and what was not checked.
func TestDetailMoveCheckShowsTheReport(t *testing.T) {
	m := newTestModel(t, goldenLangs["en"], moveCheckBackend(moveCheckFull, nil)(), wideWidth, 80)
	send(m, "enter", "X")
	screen := m.render()
	last := -1
	for _, w := range []string{"Export to another host", "blocked", "Blocks (2)", "stops only the import", "keeps its data outside the stack folder", "db: /srv/db-data",
		"Warnings (1)", "hook-1", "demo.example.org leads to the service web", "Port 8080 of the service web: open in the firewall, reason: demo site",
		"Port 8443 of the service web: whether the firewall opens it is unknown", "demo/web:1.2, architecture: amd64", "demo/db:9, architecture: unknown", "Could not be checked (2)",
		"${DATA}/db", "A block may hide here"} {
		i := strings.Index(screen, w)
		if i < 0 || i < last {
			t.Fatalf("%q is missing or out of order (%d after %d):\n%s", w, i, last, screen)
		}
		last = i
	}
}

func TestDetailMoveCheckVerdicts(t *testing.T) {
	cases := map[string]struct {
		res  control.StackMoveCheckResult
		want []string
	}{
		"clear":       {control.StackMoveCheckResult{}, []string{"possible", "Import into a source that exists  possible"}},
		"only own":    {control.StackMoveCheckResult{Blocks: []control.StackMoveIssue{{Code: control.StackMoveRootStack, Condition: control.StackMoveIntoExisting}}}, []string{"only as a source of its own"}},
		"blocked":     {control.StackMoveCheckResult{Blocks: []control.StackMoveIssue{{Code: control.StackMoveRecipe}}}, []string{"blocked"}},
		"not checked": {control.StackMoveCheckResult{NotChecked: []control.StackMoveUnchecked{{What: "run-active", Blocker: true}}}, []string{"not clear yet"}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			m := newTestModel(t, goldenLangs["en"], moveCheckBackend(c.res, nil)(), wideWidth, 80)
			send(m, "enter", "X")
			screen := m.render()
			for _, w := range c.want {
				if !strings.Contains(screen, w) {
					t.Errorf("the sheet lacks %q:\n%s", w, screen)
				}
			}
		})
	}
}

// A German sheet shows no English words of the service, also for a code that carries a reason.
func TestDetailMoveCheckIsInGerman(t *testing.T) {
	m := newTestModel(t, goldenLangs["de"], moveCheckBackend(moveCheckFull, nil)(), wideWidth, 80)
	send(m, "enter", "X")
	screen := m.render()
	for _, w := range []string{"Export auf einen anderen Host", "gesperrt", "Sperren (2)", "Importiere ihn auf dem anderen Host", "Betrifft: hook-1",
		"Port 8080 des Dienstes web: in der Firewall offen, Grund: demo site", "Architektur: unbekannt", "Konnte nicht geprüft werden (2)"} {
		if !strings.Contains(screen, w) {
			t.Errorf("the sheet lacks %q:\n%s", w, screen)
		}
	}
	for _, w := range []string{"the stack is the whole folder", "Import it as a new source", "Add a webhook"} {
		if strings.Contains(screen, w) {
			t.Errorf("the German sheet shows the English %q:\n%s", w, screen)
		}
	}
}

// A code of a newer service shows the words of the service.
func TestDetailMoveCheckShowsAnUnknownCodeAsTheServiceSaysIt(t *testing.T) {
	res := control.StackMoveCheckResult{Warnings: []control.StackMoveIssue{{Code: "newer-code", Reason: "something new", Fix: "Do the new thing."}},
		NotChecked: []control.StackMoveUnchecked{{What: "newer-part", Reason: "it could not be read"}}}
	m := newTestModel(t, goldenLangs["de"], moveCheckBackend(res, nil)(), wideWidth, 80)
	send(m, "enter", "X")
	screen := m.render()
	for _, w := range []string{"something new", "Do the new thing.", "newer-part: it could not be read"} {
		if !strings.Contains(screen, w) {
			t.Errorf("the sheet lacks %q:\n%s", w, screen)
		}
	}
}

// Names of the service come cleaned: a control character does not reach the screen.
func TestDetailMoveCheckEscapesForeignNames(t *testing.T) {
	res := control.StackMoveCheckResult{Warnings: []control.StackMoveIssue{{Code: control.StackMoveGrants, Items: []string{"evil\x1b[2J: restart"}}}}
	m := newTestModel(t, goldenLangs["en"], moveCheckBackend(res, nil)(), wideWidth, 80)
	send(m, "enter", "X")
	if screen := m.render(); strings.Contains(screen, "\x1b[2J") {
		t.Fatalf("the sheet passes an escape sequence:\n%q", screen)
	}
}

// A failed read, and a service that does not know the command, show their error in the sheet.
func TestDetailMoveCheckShowsTheError(t *testing.T) {
	for name, err := range map[string]error{"failed": errors.New("read failed"), "old service": control.NewError(control.CodeUnknownCommand, "unknown command")} {
		t.Run(name, func(t *testing.T) {
			m := newTestModel(t, goldenLangs["en"], moveCheckBackend(control.StackMoveCheckResult{}, err)(), wideWidth, 80)
			send(m, "enter", "X")
			screen := m.render()
			if !strings.Contains(screen, "another host") || !strings.Contains(screen, err.Error()) || strings.Contains(screen, "Export to another host") {
				t.Fatalf("the sheet does not show the error %q:\n%s", err, screen)
			}
		})
	}
}

// Every code of the service has a text in both languages, the German one different from the English.
func TestEveryMoveCheckCodeHasATextInBothLanguages(t *testing.T) {
	issues := []string{control.StackMoveRootStack, control.StackMoveRecipe, control.StackMoveNotSystem, control.StackMoveUncommitted,
		control.StackMoveRunActive, control.StackMoveOutsideBind, control.StackMoveOutsideFile, control.StackMoveAbsoluteBind, control.StackMoveSystemPath,
		control.StackMoveUnreadable, control.StackMoveExternalNetwork, control.StackMoveExternalVolume, control.StackMoveAnonymousVolume,
		control.StackMoveDumpWay, control.StackMoveWebhook, control.StackMoveGrants, control.StackMovePromoteSource, control.StackMoveRegistryLogin}
	// The parts the service and the client name as not checked.
	unchecked := []string{control.StackMoveUncommitted, control.StackMoveRunActive, "unresolved-paths", "included-files", "compose-files",
		"networks", "grants", "images", "registry-logins", "routes", "firewall", "webhook"}
	cat := catalog()
	for _, code := range issues {
		for _, part := range []string{"reason", "fix"} {
			id := moveIssueID(code, part)
			en, de := cat[i18n.English][id], cat[i18n.German][id]
			if en == "" || de == "" || en == de {
				t.Errorf("issue %s %s: English %q, German %q", code, part, en, de)
			}
		}
	}
	for _, what := range unchecked {
		id := moveUncheckedID(what)
		en, de := cat[i18n.English][id], cat[i18n.German][id]
		if en == "" || de == "" || en == de {
			t.Errorf("unchecked %s: English %q, German %q", what, en, de)
		}
	}
	if len(moveIssueTexts) != len(issues) || len(moveUncheckedTexts) != len(unchecked) {
		t.Errorf("the tables hold %d issues and %d unchecked parts, the test lists %d and %d", len(moveIssueTexts), len(moveUncheckedTexts), len(issues), len(unchecked))
	}
}
