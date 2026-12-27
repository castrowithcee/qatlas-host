package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

const heldRows = 26

// heldBackend holds 300 new stacks of the clone back.
func heldBackend() *fakeBackend {
	return foldersBackend().holdBack("", stackDir, 300, control.StackLimitNew)
}

// heldCases are the screens and dialogs of the stacks a limit holds back and of the limits.
func heldCases() []screenCase {
	return []screenCase{
		{id: "deployment/stacks/held", backend: heldBackend, open: pressKeys("W")},
		{id: "title:title.held.admit", window: true, backend: heldBackend, open: dialog("W", "down", "space", "l")},
		{id: "title:title.stacklimits", window: true, backend: heldBackend, open: dialog("W", "e")},
		{id: "title:title.stacklimits.set", window: true, backend: heldBackend, open: dialog("W", "e", "3", "ctrl+s")},
	}
}

// twoHeldBackend holds stacks back in the services of two engines.
func twoHeldBackend() *fakeBackend {
	b := twoEnginesBackend()
	b.holdBack(control.EngineSystem, stackDir, 1, control.StackLimitStacks)
	return b.holdBack("rootless:alice", aliceDir, 12, control.StackLimitStacks, control.StackLimitNew)
}

func TestGoldenHeldStacksInTheList(t *testing.T) {
	goldenScreens(t, "stacks.held.list", heldRows, heldBackend)
}

func TestGoldenHeldStacksOfTwoEngines(t *testing.T) {
	goldenScreens(t, "stacks.held.list.engines", heldRows, twoHeldBackend)
}

func TestGoldenHeldStacks(t *testing.T) {
	goldenScreens(t, "stacks.held", heldRows, heldBackend, "W", "down", "down", "space")
}

func TestGoldenHeldStacksOfTheNextSource(t *testing.T) {
	goldenScreens(t, "stacks.held.next", heldRows, twoHeldBackend, "W", "W")
}

func TestGoldenAdmitTicked(t *testing.T) {
	goldenScreens(t, "stacks.held.admit", heldRows, heldBackend, "W", "down", "down", "space", "down", "space", "l")
}

func TestGoldenAdmitAll(t *testing.T) {
	goldenScreens(t, "stacks.held.admitall", heldRows, heldBackend, "W", "z")
}

func TestGoldenAdmitWithoutRoot(t *testing.T) {
	goldenSudoSettings(t, "stacks.held.sudo", twoHeldBackend, "go:stacks", "W", "W", "z")
}

func TestGoldenOverviewNamesHeldStacks(t *testing.T) {
	goldenScreens(t, "overview.held", overviewRows, heldBackend, "go:overview")
}

func TestHeldStacksAreOneEntryPerSource(t *testing.T) {
	m := newTestModel(t, i18n.English, twoHeldBackend(), wideWidth, heldRows)
	screen := flat(m.render())
	for _, want := range []string{
		"1 new stack in " + stackDir + " (system) is held back and waits for your decision. Over the limit: 256 stacks in total.",
		"12 new stacks in " + aliceDir + " (rootless:alice) are held back and wait for your decision. Over the limit: 256 stacks in total, 10 new stacks at once.",
	} {
		if !strings.Contains(screen, want) {
			t.Errorf("the list lacks %q:\n%s", want, m.render())
		}
	}
	if strings.Contains(screen, "new-001") {
		t.Errorf("a held back stack stands in the list:\n%s", m.render())
	}
	send(m, "W")
	contains(t, m, "New stacks held back in "+stackDir)
	send(m, "W")
	contains(t, m, "New stacks held back in "+aliceDir)
	send(m, "W")
	contains(t, m, "New stacks held back in "+stackDir)
}

func TestAClickOnTheEntryOpensItsSource(t *testing.T) {
	m := newTestModel(t, i18n.English, twoHeldBackend(), wideWidth, heldRows)
	m.prefs.MouseEnabled, m.mouseOn = true, true
	m.render()
	clickOn(t, m, "12 new stacks in")
	contains(t, m, "New stacks held back in "+aliceDir)
	clickOn(t, m, "new-005")
	clickOn(t, m, "new-005")
	clickOn(t, m, "let ticked start")
	contains(t, m, "Let 1 new stack in past the limit?")
	clickOn(t, m, "yes, do it")
	b := m.backend.(*fakeBackend)
	if len(b.admits) != 1 || !slices.Equal(b.admits[0].Stacks, []string{"new-005"}) {
		t.Fatalf("admitted %+v", b.admits)
	}
}

func TestLeavingTheViewChangesNothing(t *testing.T) {
	b := heldBackend()
	m := newTestModel(t, i18n.English, b, wideWidth, heldRows)
	send(m, "W", "space", "esc")
	if m.shownHeld() != nil || len(b.admits)+len(b.limitSets) != 0 {
		t.Fatalf("esc: view open %v, admits %v, limits %v", m.shownHeld() != nil, b.admits, b.limitSets)
	}
	contains(t, m, "300 new stacks in "+stackDir)
	send(m, "W", "l")
	if m.modal != nil {
		t.Fatal("letting ticked stacks in asked without a tick")
	}
	contains(t, m, "Tick at least one stack")
}

func TestLetTickedAndAllStacksIn(t *testing.T) {
	for _, tc := range []struct {
		name, question, consequence string
		keys                        []string
		want                        control.AdmitStacksArgs
	}{
		{"ticked", "Let 2 new stacks in past the limit?", "After this 1 stack starts. 1 of them cannot start yet, the list of stacks then says why. 298 stacks stay held back.",
			keys("down", "down", "space", "down", "space", "l"), control.AdmitStacksArgs{Source: "srv-stacks-example", Stacks: []string{"new-003", "new-004"}}},
		{"all", "Let 300 new stacks in past the limit?", "After this 297 stacks start. 3 of them cannot start yet, the list of stacks then says why. The limits stay",
			keys("z"), control.AdmitStacksArgs{Source: "srv-stacks-example", Digest: "digest-of-the-list"}},
		{"every one ticked", "Let 300 new stacks in past the limit?", "After this 297 stacks start.",
			keys("home", "space", "l"), control.AdmitStacksArgs{Source: "srv-stacks-example", Digest: "digest-of-the-list"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := heldBackend()
			m := newTestModel(t, i18n.English, b, wideWidth, heldRows)
			send(m, seq(keys("W"), tc.keys)...)
			contains(t, m, tc.question)
			if screen := unboxed(m.render()); !strings.Contains(screen, tc.consequence) {
				t.Fatalf("the question lacks %q:\n%s", tc.consequence, m.render())
			}
			if len(b.admits) != 0 {
				t.Fatal("let in before the answer")
			}
			b.heldBy[""] = nil
			b.status.Engine.Sources[0].Held = nil
			send(m, "y")
			if len(b.admits) != 1 || b.admits[0].Source != tc.want.Source || b.admits[0].Digest != tc.want.Digest || !slices.Equal(b.admits[0].Stacks, tc.want.Stacks) {
				t.Fatalf("admitted %+v, want %+v", b.admits, tc.want)
			}
			if m.shownHeld() != nil {
				t.Fatalf("the view of a source without held back stacks stays open:\n%s", m.render())
			}
		})
	}
}

// unboxed is the text of the open dialog, or of the whole screen without one, with its wrapped lines joined. Of a line
// that also crosses the frame of a field behind the dialog, the widest part is the dialog.
func unboxed(screen string) string {
	var out []string
	for _, l := range strings.Split(screen, "\n") {
		if parts := strings.Split(l, "║"); len(parts) >= 3 {
			out = append(out, slices.MaxFunc(parts[1:len(parts)-1], func(a, b string) int { return len(a) - len(b) }))
		}
	}
	if len(out) == 0 {
		return flat(screen)
	}
	return flat(strings.Join(out, " "))
}

// Other stacks may wait by the time of the answer: nothing is let in, and the person decides on the new list.
func TestAChangedListIsShownAgain(t *testing.T) {
	for _, code := range []string{control.CodeHeldChanged, control.CodeNotHeld} {
		b := heldBackend()
		b.errs["admit:"] = control.NewError(code, "changed")
		m := newTestModel(t, i18n.English, b, wideWidth, heldRows)
		send(m, "W", "z")
		b.heldBy[""][0].Stacks = b.heldBy[""][0].Stacks[:3]
		b.heldBy[""][0].Count = 3
		send(m, "y")
		contains(t, m, "The held back stacks changed meanwhile")
		contains(t, m, "3 new stacks wait for your decision")
		if m.modal != nil || len(m.sf.held.list.Ticked()) != 0 {
			t.Fatalf("%s: a question or a tick stays:\n%s", code, m.render())
		}
	}
}

func TestLettingInWithoutRootBindsTheCommandToTheList(t *testing.T) {
	b := twoHeldBackend()
	m, f := sudoStackModel(t, i18n.English, b, wideWidth, heldRows)
	f.reports = func([]string) string {
		return `[{"source":"srv-main","engine":"rootless:alice","admitted":12,"starts":9,"left":0}]`
	}
	send(m, "W", "W", "z", "y")
	want := "stack admit --source srv-main --yes --output json --all --expect-digest digest-of-the-list --engine rootless:alice"
	if len(f.reqs) != 1 || strings.Join(f.reqs[0].Args, " ") != want {
		t.Fatalf("ran %+v", f.reqs)
	}
	contains(t, m, "12 new stacks are let in. After this 9 stacks start.")
	send(m, "space", "l", "y")
	if got := strings.Join(f.reqs[len(f.reqs)-1].Args, " "); got != "stack admit --source srv-main --yes --output json --engine rootless:alice -- new-001" {
		t.Fatalf("ran %s", got)
	}
}

func TestTheOverviewLeadsToTheHeldStacks(t *testing.T) {
	m := newTestModel(t, i18n.English, heldBackend(), wideWidth, overviewRows)
	send(m, "go:overview")
	for range 40 {
		if strings.HasPrefix(m.ov.key, heldPrefix) {
			break
		}
		send(m, "down")
	}
	contains(t, m, "300 new stacks in "+stackDir)
	send(m, "enter")
	if m.area != areaStacks || m.shownHeld() == nil {
		t.Fatalf("enter on the line opened %s:\n%s", m.area, m.render())
	}
}

// An older service has neither the commands nor the fields: the areas stay as they were, without a failure.
func TestAnOlderServiceHasNoHeldStacks(t *testing.T) {
	b := foldersBackend()
	for _, call := range []string{"limits:", "held:"} {
		b.errs[call] = control.NewError(control.CodeUnknownCommand, "unknown command")
	}
	m := newTestModel(t, i18n.English, b, wideWidth, heldRows)
	send(m, "W")
	if m.shownHeld() != nil || toldFailure(m) != "" || strings.Contains(m.render(), "held back") {
		t.Fatalf("an older service shows held back stacks:\n%s", m.render())
	}
	send(m, "tab:deployment/limits")
	contains(t, m, "This version of the deploy service has no limits to set.")
	send(m, "e")
	if toldFailure(m) != "" || m.set.form != nil {
		t.Fatalf("the limits of an older service can be changed:\n%s", m.render())
	}
}

func TestAFilterLimitsWhatIsTicked(t *testing.T) {
	m := newTestModel(t, i18n.English, heldBackend(), wideWidth, heldRows)
	send(m, seq(keys("W", "/"), typed("new-29"), keys("enter", "home", "space", "l"))...)
	contains(t, m, "Let 10 new stacks in past the limit?")
	if m.modal.kind != modalSheet || !slices.ContainsFunc(m.modal.dialog.Hints(), func(h kittui.Hint) bool { return h.Action == actYes }) {
		t.Fatal("ten names do not scroll in a sheet")
	}
}
