package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/castrowithcee/qatlas-host/internal/areas"
)

// ActionAreaOn is "area.on deploy [--enable-deploy]": it shows the purpose area, as 'qhost area on' does. With
// OptionEnableDeploy it sets the deploy service up first.
const ActionAreaOn = "area.on"

// AreaHost names the file of the purpose areas that the action records and checks. Tests point it at an invented one.
type AreaHost struct{ File string }

// RegisterAreaActions adds the action of the purpose areas, reading the host through h.
func RegisterAreaActions(r *Registry, h AreaHost) error {
	return r.Register(Definition{ID: ActionAreaOn, Plan: h.planOn, Inverse: h.inverseOn, CutOff: cutOff(cutOffFile)})
}

func (h AreaHost) planOn(args []string, _ []byte) (Plan, error) {
	enable := len(args) == 2 && args[1] == OptionEnableDeploy
	if (len(args) != 1 && !enable) || args[0] != areas.Deploy {
		return Plan{}, Argf("%s takes the purpose area %s and optionally %s", ActionAreaOn, areas.Deploy, OptionEnableDeploy)
	}
	cmds := []Command{{Argv: []string{qhostProgram, "area", "on", areas.Deploy}}}
	sentence := fmt.Sprintf("Turn the purpose area %s on with 'qhost area on %s', so the interface shows it. Undo puts %s back as it "+
		"was, if nobody changed it since.", areas.Deploy, areas.Deploy, h.File)
	if enable {
		cmds = append([]Command{{Argv: []string{qhostProgram, "deploy-service", "setup", "--confirm", "--yes"}}}, cmds...)
		sentence = "Set up the deploy service with 'qhost deploy-service setup' first; it stays if this change is undone. " + sentence
	}
	var st fileState
	return Plan{
		Sentence:     sentence,
		Commands:     cmds,
		PartialSteps: true,
		Capture: func(ctx context.Context) (json.RawMessage, error) {
			if enable && !dockerInstalled() {
				return nil, Refusef("the deploy service needs Docker and this host has none. Install it first with the recipe docker: " +
					"sudo qhost software install docker. qhost changed nothing")
			}
			choices, err := areas.Read(h.File)
			if err != nil {
				return nil, Refusef("%v", err)
			}
			if st, err = captureFile(h.File); err != nil {
				return nil, err
			}
			content, err := areas.Content(choices, areas.Deploy, true)
			if err != nil {
				return nil, err
			}
			st.writes(ctx, content)
			return json.Marshal(st)
		},
		Seal: func(context.Context) (json.RawMessage, error) {
			after, err := resultOf(h.File)
			if err != nil {
				return nil, err
			}
			st.After = &after
			return json.Marshal(st)
		},
		Check: func(context.Context) error {
			if choices, err := areas.Read(h.File); err != nil || !choices[areas.Deploy] {
				return errors.Join(fmt.Errorf("the purpose area %s is not on after the change", areas.Deploy), err)
			}
			return nil
		},
	}, nil
}

// inverseOn puts the file of the areas back, which restores also the case of no stored choice.
func (h AreaHost) inverseOn(prev json.RawMessage) (Plan, error) {
	var st fileState
	if err := decodeState(prev, &st); err != nil {
		return Plan{}, err
	}
	if err := checkFileState(st); err != nil || st.Path != h.File {
		return Plan{}, errors.New("the recorded state of the purpose areas file is not usable")
	}
	in, err := json.Marshal(st)
	if err != nil {
		return Plan{}, err
	}
	return Plan{
		Sentence: fmt.Sprintf("Take the change back: write %s as it was before, if nobody changed it since. A deploy service that "+
			"is set up stays, and nothing is removed.", h.File),
		Commands: []Command{{Argv: []string{stepFileRestore, h.File}, Builtin: true, Secret: in, SecretLabel: previousContentLabel}},
	}, nil
}
