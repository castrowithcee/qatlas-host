package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// updateTarget is the one-time jump of an update plan: the version a variable moves to, instead of the one the
// rules allow. It never changes the settings of the stack.
type updateTarget struct {
	version, variable string
	// http is the HTTP check of the stack, nil when it has none; the question says what it proves.
	http *control.StackHTTPSettings
}

// majorKeys is the key of the one-time update to the newest major version. It is no letter, as every letter is taken.
func majorKeys() []kittui.Action {
	return []kittui.Action{act(actMajor, kittui.LevelLetter, textKeyMajor, "*")}
}

// majorTarget is the newest major version the stored detection found for the stack, with its variable. A stack
// with several variables takes the first that has one.
func (m *Model) majorTarget(engine, stack string) (updateTarget, bool) {
	items, _ := m.versionItems(engine, stack)
	if i := slices.IndexFunc(items, func(it versionItem) bool { return it.major != "" }); i >= 0 {
		return updateTarget{version: items[i].major, variable: items[i].variable}, true
	}
	return updateTarget{}, false
}

// beginMajor opens the confirmation of the jump of the stack in the detail. It always runs as root or through
// sudo: a grant does not cover an update to a chosen version.
func (m *Model) beginMajor() tea.Cmd {
	stack, ok := m.detailStack()
	if !ok || m.detailBusy() {
		return nil
	}
	engine := m.stackEngineOf(stack)
	to, found := m.majorTarget(engine, stack)
	if !found {
		return nil
	}
	p := plan{kind: kindUpdate, stacks: []string{stack}, to: &to}
	if engine != "" {
		p.engines = []string{engine}
	}
	return m.readMajorCheck(p)
}

// updateArgs are the arguments of the service call of one stack of an update plan.
func (p plan) updateArgs(stack string) control.UpdateRunArgs {
	a := control.UpdateRunArgs{Stacks: []string{stack}}
	if p.to != nil {
		a.Version, a.Variable = p.to.version, p.to.variable
	}
	return a
}

// changelogArgs are the arguments of the release notes of one stack of an update plan: the major releases above
// the ceiling for a jump, else the notes up to the version the rules allow.
func (p plan) changelogArgs(stack string) control.ChangelogArgs {
	return control.ChangelogArgs{Stack: stack, Major: p.to != nil}
}

// sudoFlags are the flags after the verb of the command that does the update through sudo.
func (p plan) sudoFlags() []string {
	if p.to == nil {
		return nil
	}
	return []string{"--version", p.to.version, "--var", p.to.variable}
}

// majorQuestion is the question of a jump and what follows: the way by update.major, the observation, that the
// ceiling stays, and what the check of the stack proves.
func (m *Model) majorQuestion(p plan) (ask, what string) {
	t := m.text
	way := textWhatMajorStep
	if m.rowOf(p.engineAt(0), p.stacks[0]).major == "direct" {
		way = textWhatMajorDirect
	}
	return t.Lookup(textAskMajor, p.stacks[0], p.to.version), t.Lookup(way) + t.Lookup(textMajorObserve) + " " + m.majorProof(p.to)
}
