package cli

import (
	"errors"
	"fmt"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// switchFollow switches whether an instance follows the host. The instance of a rootless engine (user set) is
// not the admin's own, so the host reads its events only while the host service lists it: 'on' lists it first and
// then sets the instance, 'off' resets the instance first and then takes it off the list. The system instance
// (user empty) needs no entry. When the second step fails the half switch is named with the command that
// repeats it; nothing is switched silently.
func switchFollow(user string, on bool, allow func(bool) error, set func(bool) (control.NotifyFollowInfo, error)) (control.NotifyFollowInfo, error) {
	if user == "" {
		return set(on)
	}
	word := "off"
	if on {
		word = "on"
	}
	retry := fmt.Sprintf("sudo qhost notify follow %s --engine %s%s", word, rootlessPrefix, user)
	if on {
		if err := allow(true); err != nil {
			return control.NotifyFollowInfo{}, err
		}
		info, err := set(true)
		if err != nil {
			return info, halfSwitched(err, "The host service lists this instance, but the instance is not set to follow the host.", retry)
		}
		return info, nil
	}
	info, err := set(false)
	if err != nil {
		return info, err
	}
	if err := allow(false); err != nil {
		return info, halfSwitched(err, "The instance sends through its own channels again, but the host service still lists it.", retry)
	}
	return info, nil
}

// halfSwitched is the failure of the second step: the state it left and the command that repeats the switch.
func halfSwitched(err error, state, retry string) error {
	f := &cli.Failure{Code: output.CodeRuntime, Cause: err, NextStep: "Run '" + retry + "' again."}
	var inner *cli.Failure
	if errors.As(err, &inner) {
		f.Code = inner.Code
		f.Message = state + " " + inner.Message + ". Run '" + retry + "' again."
		return f
	}
	f.Message = state + " " + err.Error() + ". Run '" + retry + "' again."
	return f
}
