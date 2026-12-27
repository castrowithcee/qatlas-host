package tui

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

var toLimits = keys("tab:deployment/limits")

func TestGoldenLimits(t *testing.T) {
	goldenScreens(t, "settings.limits", settingsRows, heldBackend, toLimits...)
}

func TestGoldenLimitsOfTwoInstances(t *testing.T) {
	goldenScreens(t, "settings.limits.instances", 30, func() *fakeBackend {
		b := twoHeldBackend()
		b.errs = map[string]error{"limits:": control.NewError(control.CodeUnknownCommand, "unknown command")}
		return b
	}, toLimits...)
}

func TestGoldenLimitsForm(t *testing.T) {
	goldenScreens(t, "settings.limits.form", settingsRows, heldBackend, seq(toLimits, keys("e"))...)
}

func TestGoldenLimitsQuestion(t *testing.T) {
	goldenScreens(t, "settings.limits.question", settingsRows, heldBackend, seq(toLimits, limitKeys("400", "300"), keys("ctrl+s"))...)
}

func TestGoldenLimitsQuestionWithoutRoot(t *testing.T) {
	goldenSudoSettings(t, "settings.limits.sudo", heldBackend, seq(toLimits, limitKeys("400", "300"), keys("ctrl+s"))...)
}

// limitKeys open the form and replace both limits.
func limitKeys(total, atOnce string) []string {
	clear := keys("backspace", "backspace", "backspace")
	return seq(keys("e"), clear, typed(total), keys("tab"), clear, typed(atOnce))
}

func TestRaisingALimitNamesHowManyStart(t *testing.T) {
	for _, tc := range []struct {
		total, atOnce, want string
	}{
		{"400", "300", "After this 300 stacks start."},
		{"256", "300", "After this no stack starts. 300 stacks stay held back."},
	} {
		b := heldBackend()
		m := newTestModel(t, i18n.English, b, wideWidth, settingsRows)
		send(m, seq(toLimits, limitKeys(tc.total, tc.atOnce), keys("ctrl+s"))...)
		if screen := unboxed(m.render()); !strings.Contains(screen, tc.want) || len(b.limitSets) != 0 {
			t.Fatalf("the question lacks %q or set the limits already:\n%s", tc.want, m.render())
		}
		send(m, "y")
		if len(b.limitSets) != 1 || *b.limitSets[0].MaxNew != 300 || (b.limitSets[0].MaxStacks != nil) != (tc.total != "256") {
			t.Fatalf("set %+v", b.limitSets)
		}
		contains(t, m, "The limits are changed.")
		contains(t, m, "New stacks at once: at most 300")
	}
}

func TestTheFormRefusesWhatIsNoLimit(t *testing.T) {
	for _, tc := range []struct{ total, atOnce, want string }{
		{"0", "10", "no whole number from 1 to 2000"}, {"2001", "10", "no whole number from 1 to 2000"},
		{"many", "10", "no whole number from 1 to 2000"}, {"256", "10", "Nothing differs from the limits set now"},
	} {
		b := heldBackend()
		m := newTestModel(t, i18n.English, b, wideWidth, 40)
		calls := b.called("limits")
		send(m, seq(toLimits, limitKeys(tc.total, tc.atOnce), keys("ctrl+s"))...)
		contains(t, m, tc.want)
		if m.modal != nil || b.called("limits") != calls+1 {
			t.Errorf("%s/%s: asked or read the limits again", tc.total, tc.atOnce)
		}
	}
}

func TestTheViewRaisesTheLimitOfItsService(t *testing.T) {
	b := twoHeldBackend()
	m, f := sudoStackModel(t, i18n.English, b, wideWidth, heldRows)
	f.reports = func([]string) string {
		return `{"max_stacks":256,"max_new":20,"highest":2000,"known":20,"held":12,"starts":12,"left":0}`
	}
	b.heldBy["rootless:alice"][0].Limits = []string{control.StackLimitNew}
	send(m, seq(keys("W", "W", "e", "backspace", "backspace"), typed("20"), keys("ctrl+s"))...)
	if screen := unboxed(m.render()); !strings.Contains(screen, "limits for new stacks of rootless:alice?") || !strings.Contains(screen, "After this 12 stacks start.") {
		t.Fatalf("no question for the service of the view:\n%s", m.render())
	}
	send(m, "y")
	want := "stack limits set --max-new 20 --yes --output json --engine rootless:alice"
	if len(f.reqs) != 1 || strings.Join(f.reqs[0].Args, " ") != want {
		t.Fatalf("ran %+v", f.reqs)
	}
	contains(t, m, "The limits are changed. After this 12 stacks start.")
}
