package tui

import (
	"context"
	"slices"
	"strings"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// fieldRestoreEngine is the field that chooses the Docker engine of a stack to restore, and engineAuto its choice
// that leaves the engine to the name of the stack.
const (
	fieldRestoreEngine = "engine"
	engineAuto         = "auto"
)

// restoreEngineFields is the field for the engine of a restore; a host with one engine has none.
func (m *Model) restoreEngineFields() []kittui.FormField {
	if !m.multiEngine() {
		return nil
	}
	choices := []kittui.Choice{choice(engineAuto, textBkrEngineAuto)}
	for _, e := range m.offeredEngines() {
		choices = append(choices, kittui.Choice{ID: kittui.ChoiceID(e), Label: dataLabel(e)})
	}
	return []kittui.FormField{choiceField(fieldRestoreEngine, textFieldBkrEngine, textHintBkrEngine, choices, engineAuto)}
}

// enginesWithStack are the engines that list a stack of this name, sorted.
func (m *Model) enginesWithStack(stack string) []string {
	var out []string
	for _, s := range m.snap.stacks.Stacks {
		if s.Name == stack && s.Engine != "" && !slices.Contains(out, s.Engine) {
			out = append(out, s.Engine)
		}
	}
	slices.Sort(out)
	return out
}

// restoreCtx is the context that reaches the deploy service of the engine of the stack: the engine chosen, else the one
// engine that has the stack. Several engines with the name are a problem of the form; none leaves the engine to the
// backend, which then names the system engine.
func (m *Model) restoreCtx(f *settingsForm, v map[kittui.FieldID]kittui.FormValue, stack string) (context.Context, bool) {
	engine := string(v[fieldRestoreEngine].Choice)
	if engine == "" || engine == engineAuto {
		engine = ""
		switch have := m.enginesWithStack(stack); len(have) {
		case 0:
		case 1:
			engine = have[0]
		default:
			f.problems(kittui.FormProblem{Field: fieldRestoreEngine, Cause: m.text.Lookup(textBkrEngineSeveral, kittui.Escape(stack), kittui.Escape(strings.Join(have, ", "))),
				NextStep: m.text.Lookup(textFormFix)})
			return nil, false
		}
	}
	return m.engineCtx(engine), true
}
