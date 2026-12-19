package tui

import "testing"

// rolloutDialogCases are the states and dialogs of Deployment > Changes. The command behind a commit is recorded and
// its end is held back, so nothing runs.
func rolloutDialogCases() []screenCase {
	held := func(t *testing.T, m *Model) *heldRollout {
		personHost(m)
		f := &fakeRoot{}
		m.root = f.hook()
		send(m, "go:changes")
		return holdRollout(t, m, f, "demo-stack", "mail-relay", "shop")
	}
	return []screenCase{
		{id: "deployment/changes/setup", open: notSetUp("go:changes")},
		{id: "deployment/changes/progress", backend: pageBackend, open: func(t *testing.T, m *Model) { held(t, m) }},
		{id: "title:title.rollout", window: true, backend: pageBackend, open: dialog("go:changes", "space", "+")},
		{id: "title:title.rolloutdone", window: true, backend: pageBackend, open: func(t *testing.T, m *Model) {
			h := held(t, m)
			send(m, "esc")
			h.end(rollReport, nil)
		}},
	}
}
