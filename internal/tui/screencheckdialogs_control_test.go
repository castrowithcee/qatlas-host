package tui

import "testing"

// controlOpen opens the Control area on the invented hosts h as a person without root and presses keys.
func controlOpen(h func() *fakeHosts, keys ...string) func(*testing.T, *Model) {
	return func(_ *testing.T, m *Model) {
		personHost(m)
		hosts := h()
		m.hosts, m.ctl.on = hosts, true
		send(m, "go:control")
		send(m, keys...)
	}
}

// directOpen opens the view of a host that permits every group and presses keys.
func directOpen(keys ...string) func(*testing.T, *Model) {
	return func(_ *testing.T, m *Model) {
		personHost(m)
		m.hosts, m.ctl.on = demoAllPermHosts(), true
		send(m, "go:control")
		send(m, "enter")
		send(m, keys...)
	}
}

// stackOpen opens the view of a host that permits every action on a stack and presses keys.
func stackOpen(keys ...string) func(*testing.T, *Model) {
	return func(_ *testing.T, m *Model) {
		personHost(m)
		m.hosts, m.ctl.on = demoStackPermHosts(), true
		send(m, "go:control")
		send(m, "enter")
		send(m, keys...)
	}
}

// controlDialogCases are the forms and questions of the Control area, over invented hosts that nothing is sent to.
func controlDialogCases() []screenCase {
	return append(append(deviceDialogCases(), profileSendCases()...), []screenCase{
		{id: "control/control/moveselect", open: controlOpen(demoMoveHosts, "enter", "v")},
		{id: "control/control/movetarget", open: controlOpen(demoMoveHosts, moveToPreview[:6]...)},
		{id: "control/control/movepreview", open: controlOpen(demoMoveHosts, moveToPreview...)},
		{id: "control/control/moveprogress", open: controlOpen(demoMoveHosts, "V", "enter")},
		{id: "control/control/moves", open: controlOpen(demoMoveHosts, "V")},
		{id: "title:title.ctlmovestart", window: true, open: controlOpen(demoMoveHosts, seq(moveToPreview, keys("enter"))...)},
		{id: "title:title.ctlmovecancel", window: true, open: controlOpen(demoMoveHosts, "V", "enter", "X")},
		{id: "title:title.ctlgroup", window: true, open: controlOpen(demoGroupHosts, "end", "g")},
		{id: "title:title.ctlgrouprename", window: true, open: controlOpen(demoGroupHosts, "home", "r")},
		{id: "title:title.ctlroute", window: true, open: controlOpen(demoHosts, "end", "o")},
		{id: "title:title.ctlrecipe", window: true, open: controlOpen(demoProposeHosts, "enter", "p")},
		{id: "title:title.ctlservice", window: true, open: controlOpen(demoProposeHosts, "enter", "S")},
		{id: "title:title.ctldirectservice", window: true, open: directOpen("S")},
		{id: "title:title.ctldirectupdates", window: true, open: directOpen("I")},
		{id: "title:title.ctlrecipeset", window: true, open: directOpen(seq(chooseRecipe("caddy", true), keys("ctrl+s"))...)},
		{id: "title:title.ctlupdates", window: true, open: controlOpen(demoProposeHosts, "enter", "I")},
		{id: "title:title.ctlstrestart", window: true, open: controlOpen(demoProposeHosts, "enter", "ctrl+r")},
		{id: "title:title.ctlstupdate", window: true, open: controlOpen(demoProposeHosts, "enter", "u")},
		{id: "title:title.ctlstdeploy", window: true, open: controlOpen(demoProposeHosts, "enter", "a")},
		{id: "title:title.ctlstrunrestart", window: true, open: stackOpen("ctrl+r")},
		{id: "title:title.ctlstrunupdate", window: true, open: stackOpen("u")},
		{id: "title:title.ctlstcontainer", window: true, open: stackOpen("t")},
		{id: "title:title.ctlstcheck", window: true, open: stackOpen("G")},
		{id: "title:title.ctlwithdraw", window: true, open: controlOpen(demoProposeHosts, "enter", "x")},
		{id: "title:title.ctlshowkeys", window: true, open: controlOpen(keysHost, "enter", "s")},
		{id: "title:title.ctlkeysshown", window: true, open: func(t *testing.T, m *Model) {
			controlOpen(keysHost, "enter")(t, m)
			m.root = (&fakeRoot{report: `[{"host":"web.example.org","target":"disk","key":"` + placeholderBackupKey +
				`","kept_at":"2026-11-20T08:00:00Z","coupled":true,"host_key_fingerprint":"SHA256:demo"}]`}).hook()
			send(m, "s", "y")
		}},
	}...)
}
