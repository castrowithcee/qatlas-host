package hostproposal

import (
	"errors"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// Device is another device of a control station that a proposal gives access to the host.
type Device = hostchange.Admission

// DeviceAction is the action that gives a Device access; its arguments are Device.Args.
const DeviceAction = hostchange.ActionControlAdmit

// ProfileAction is the action that assigns the profile a control station proposed.
const ProfileAction = hostchange.ActionProfileReceive

// ParseDevice reads the arguments of DeviceAction.
func ParseDevice(args []string) (Device, error) { return hostchange.ParseAdmission(args) }

// CheckDevice refuses a proposal of another device of a control station unless it is one of the station by: action, args
// and keys must be the change that by asks for and nothing else. It is the only way to propose that change.
func (c Checker) CheckDevice(by, action string, args, keys []string) (Device, error) {
	if by == "" {
		return Device{}, errors.New("another device is proposed by a control station, not by a user of the host")
	}
	if action != DeviceAction || len(keys) > 0 {
		return Device{}, errors.New("the content is not that of another device")
	}
	a, err := ParseDevice(args)
	if err != nil {
		return a, err
	}
	if a.By != by {
		return a, errors.New("the content names another control station than the one that proposed it")
	}
	_, _, err = c.Plan(action, args, nil, "")
	return a, err
}
