package tui

import (
	"strings"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// observeTexts is the warning of each action that touches a running observation, by the action key of the control package.
var observeTexts = map[string]kittui.TextID{
	control.ObserveActionStop:          textObserveStop,
	control.ObserveActionRestart:       textObserveRestart,
	control.ObserveActionDeploy:        textObserveDeploy,
	control.ObserveActionRollback:      textObserveRollback,
	control.ObserveActionBackupRestore: textObserveBackupRestore,
	control.ObserveActionSettingsSet:   textObserveSettingsSet,
}

// planObserveActions maps the kinds of action that touch an observation to their key.
var planObserveActions = map[actionKind]string{
	kindStop: control.ObserveActionStop, kindRestart: control.ObserveActionRestart, kindDeploy: control.ObserveActionDeploy,
}

// withObserve appends to a question's consequence the warning for every stack of the action that is under observation;
// the consequence stays as it is for stacks outside one.
func (m *Model) withObserve(consequence, action string, stacks, engines []string) string {
	id, ok := observeTexts[action]
	if !ok {
		return consequence
	}
	parts := []string{consequence}
	for i, stack := range stacks {
		engine := ""
		if i < len(engines) {
			engine = engines[i]
		}
		if o := m.observeOf(engine, stack); o != nil {
			parts = append(parts, m.text.Lookup(id, stack, o.Until.In(m.loc).Format(lastRunLayout)))
		}
	}
	return strings.Join(parts, " ")
}

// planConsequence is the consequence of a plan's question with the observation warning of its action.
func (m *Model) planConsequence(p plan) string {
	c := m.text.Lookup(kindTexts[p.kind].consequence)
	if p.recreate {
		c = m.text.Lookup(textWhatStartRecreate)
	}
	if action, ok := planObserveActions[p.kind]; ok {
		engines := make([]string, len(p.stacks))
		for i := range p.stacks {
			engines[i] = p.engineAt(i)
		}
		return m.withObserve(c, action, p.stacks, engines)
	}
	return c
}

// stackObserve is withObserve for one stack of the engine it runs on.
func (m *Model) stackObserve(consequence, action, stack string) string {
	return m.withObserve(consequence, action, []string{stack}, []string{m.stackEngineOf(stack)})
}
