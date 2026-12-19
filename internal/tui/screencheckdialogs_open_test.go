package tui

import (
	"testing"
)

// personHost makes the model a person without root: commands of the dialogs go through the recording sudo hook.
func personHost(m *Model) { m.euid, m.human = func() int { return 1000 }, func() int { return 1000 } }

// rootHost makes the model run as root, the person behind it being the user 1000.
func rootHost(m *Model) { m.euid, m.human = func() int { return 0 }, func() int { return 1000 } }

// dialog opens a screen as a person without root and presses keys on the page of the area.
func dialog(keys ...string) func(*testing.T, *Model) {
	return func(_ *testing.T, m *Model) {
		personHost(m)
		send(m, keys...)
	}
}

// dialogAsRoot is dialog for a model that runs as root.
func dialogAsRoot(keys ...string) func(*testing.T, *Model) {
	return func(_ *testing.T, m *Model) {
		rootHost(m)
		send(m, keys...)
	}
}
