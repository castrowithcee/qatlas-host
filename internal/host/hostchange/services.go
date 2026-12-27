package hostchange

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/castrowithcee/qatlas-host/internal/host/hostservices"
	"github.com/castrowithcee/qatlas-host/internal/host/ownunits"
)

// The service actions start, stop, restart and enable or disable a systemd service. Each takes the full unit
// name, such as nginx.service. The services of qhost itself are never changed here.
const (
	ActionServiceStart   = "service.start"
	ActionServiceStop    = "service.stop"
	ActionServiceRestart = "service.restart"
	ActionServiceEnable  = "service.enable"
	ActionServiceDisable = "service.disable"
)

// notReversibleRestart is the reason the journal gives for a restart.
const notReversibleRestart = "a restart cannot be undone: the run of the service before it is gone"

// serviceState is the journal state of a service action: what an undo needs to know about the service before.
type serviceState struct {
	Unit   string `json:"unit"`
	Active string `json:"active_state"`
	Boot   string `json:"unit_file_state"`
}

// serviceStep is one change of a service. back is the step that takes it back, nil when none does.
type serviceStep struct {
	id, verb, sentence string
	back               *serviceStep
	// refuse says why the change does not apply to the service as it is now; nil lets it run.
	refuse func(unit string, s hostservices.Service) error
	// done checks the service after the change.
	done func(unit string, s hostservices.Service) error
}

func running(s hostservices.Service) bool {
	switch s.Active {
	case "active", "activating", "reloading":
		return true
	}
	return s.Oneshot && s.Active == "inactive"
}

func refuseMasked(unit string, s hostservices.Service) error {
	if s.Boot == "masked" {
		return Refusef("%s is masked and cannot be started", unit)
	}
	return nil
}

func bootRefusal(want, already string) func(string, hostservices.Service) error {
	return func(unit string, s hostservices.Service) error {
		switch s.Boot {
		case want:
			return nil
		case already:
			return Refusef("nothing to change: %s is %s already", unit, already)
		}
		return Refusef("%s cannot be switched: its unit file state is %q, not %s or %s", unit, s.Boot, hostservices.BootEnabled, hostservices.BootDisabled)
	}
}

func startedOK(unit string, s hostservices.Service) error {
	if !running(s) {
		return fmt.Errorf("%s is %s after the start", unit, s.Active)
	}
	return nil
}

var (
	stepStart = &serviceStep{id: ActionServiceStart, verb: "start",
		sentence: "Start %s now. Whether it starts at boot does not change.",
		refuse: func(unit string, s hostservices.Service) error {
			if s.State == hostservices.StateRunning {
				return Refusef("nothing to change: %s is running already", unit)
			}
			return refuseMasked(unit, s)
		},
		done: startedOK}
	stepStop = &serviceStep{id: ActionServiceStop, verb: "stop",
		sentence: "Stop %s now. Whether it starts at boot does not change.",
		refuse: func(unit string, s hostservices.Service) error {
			if s.Active == "inactive" {
				return Refusef("nothing to change: %s is stopped already", unit)
			}
			return nil
		},
		done: func(unit string, s hostservices.Service) error {
			if s.Active != "inactive" {
				return fmt.Errorf("%s is %s after the stop", unit, s.Active)
			}
			return nil
		}}
	stepRestart = &serviceStep{id: ActionServiceRestart, verb: "restart",
		sentence: "Restart %s: it stops and starts again, so it is briefly not available.",
		refuse:   refuseMasked, done: startedOK}
	stepEnable = &serviceStep{id: ActionServiceEnable, verb: "enable",
		sentence: "Start %s at every boot from now on. It does not start it now.",
		refuse:   bootRefusal(hostservices.BootDisabled, hostservices.BootEnabled),
		done: func(unit string, s hostservices.Service) error {
			if s.Boot != hostservices.BootEnabled {
				return fmt.Errorf("%s is %q after enable", unit, s.Boot)
			}
			return nil
		}}
	stepDisable = &serviceStep{id: ActionServiceDisable, verb: "disable",
		sentence: "Stop starting %s at boot. A running service keeps running until it is stopped or the host restarts.",
		refuse:   bootRefusal(hostservices.BootEnabled, hostservices.BootDisabled),
		done: func(unit string, s hostservices.Service) error {
			if s.Boot != hostservices.BootDisabled {
				return fmt.Errorf("%s is %q after disable", unit, s.Boot)
			}
			return nil
		}}
)

func init() {
	// start and stop undo each other, as do enable and disable; a restart has no inverse.
	stepStart.back, stepStop.back = stepStop, stepStart
	stepEnable.back, stepDisable.back = stepDisable, stepEnable
}

// RegisterServiceActions adds the service actions, reading the host through rd.
func RegisterServiceActions(r *Registry, rd hostservices.Reader) error {
	a := serviceActions{rd}
	for _, st := range []*serviceStep{stepStart, stepStop, stepRestart, stepEnable, stepDisable} {
		def := Definition{ID: st.id, Plan: func(args []string, _ []byte) (Plan, error) { return a.plan(st, args) }}
		if st.back != nil {
			def.Inverse = func(prev json.RawMessage) (Plan, error) { return a.inverse(st, prev) }
			def.CutOff = cutOff(func(ctx context.Context, was *serviceState) error { return a.cutOff(ctx, st, *was) })
		}
		if err := r.Register(def); err != nil {
			return err
		}
	}
	return nil
}

type serviceActions struct{ rd hostservices.Reader }

func (serviceActions) unit(id string, args []string) (string, error) {
	if len(args) != 1 {
		return "", Argf("%s needs the full name of one service, such as nginx.service", id)
	}
	if err := hostservices.ValidUnit(args[0]); err != nil {
		return "", Argf("%v", err)
	}
	if ownunits.Is(args[0]) {
		return "", Refusef("%s is a service of qhost and is managed by qhost itself (qhost doctor, qhost update), not here", args[0])
	}
	return args[0], nil
}

func (a serviceActions) plan(st *serviceStep, args []string) (Plan, error) {
	unit, err := a.unit(st.id, args)
	if err != nil {
		return Plan{}, err
	}
	plan := Plan{
		Sentence: fmt.Sprintf(st.sentence, unit),
		Commands: []Command{{Argv: []string{"systemctl", st.verb, "--", unit}}},
		Capture: func(ctx context.Context) (json.RawMessage, error) {
			s, err := a.rd.Show(ctx, unit)
			if err != nil {
				return nil, Refusef("%v", err)
			}
			if err := st.refuse(unit, s); err != nil {
				return nil, err
			}
			return json.Marshal(serviceState{Unit: unit, Active: s.Active, Boot: s.Boot})
		},
		Check: func(ctx context.Context) error {
			s, err := a.rd.Show(ctx, unit)
			if err != nil {
				return err
			}
			return st.done(unit, s)
		},
	}
	if st.back == nil {
		plan.NotReversible = notReversibleRestart
	}
	return plan, nil
}

// cutOff: the service is as before the change, or already as the opposite step leaves it.
func (a serviceActions) cutOff(ctx context.Context, st *serviceStep, was serviceState) error {
	s, err := a.rd.Show(ctx, was.Unit)
	if err == nil && (s.Active == was.Active && s.Boot == was.Boot || st.back.done(was.Unit, s) == nil) {
		return errNothingStands
	}
	return nil // a service that cannot be read is refused by the undo
}

// inverse is the plan of the opposite step for the unit the journal recorded.
func (a serviceActions) inverse(st *serviceStep, prev json.RawMessage) (Plan, error) {
	var state serviceState
	if err := decodeState(prev, &state); err != nil {
		return Plan{}, err
	}
	plan, err := a.plan(st.back, []string{state.Unit})
	if err != nil {
		return Plan{}, fmt.Errorf("the recorded service cannot be restored: %w", err)
	}
	plan.Sentence = "Take the change back: " + plan.Sentence
	return plan, nil
}
