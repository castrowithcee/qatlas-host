package service

import (
	"encoding/json"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// overrideOf names the lock a request asks to override, from its arguments, for the action log. The arguments of
// an unknown or malformed request name none. Whether the request may override is decided by the class of the
// command (root only), not here.
func overrideOf(command string, raw json.RawMessage) string {
	if command != control.SourceCommitCommand {
		return ""
	}
	var a struct {
		Force bool `json:"force"`
	}
	if json.Unmarshal(raw, &a) != nil || !a.Force {
		return ""
	}
	return control.OverrideForce
}
