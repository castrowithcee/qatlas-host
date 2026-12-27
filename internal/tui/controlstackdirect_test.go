package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// demoStackPermHosts permits every action on the stack shop and keeps two direct actions on stacks, one without a time.
func demoStackPermHosts() *fakePermHosts {
	f := &fakePermHosts{fakeHosts: demoProposeHosts(), allowed: control.StationStackAllowedResult{Stacks: []control.StationStackAllowed{
		{Engine: control.EngineSystem, Stack: "shop", Actions: control.GrantActions, Containers: []string{"shop-app-1", "shop-db-1"}}}}}
	f.stacks = control.StationStackOrdersResult{Unanswered: true, More: true, Orders: []control.StationOrder{
		{Number: strings.Repeat("c", 32), Action: control.GrantActionContainerRestart, Args: []string{control.EngineSystem, "shop", "shop-db-1"},
			State: control.StationOrderDone, Started: at(28, 9, 5)},
		{Number: strings.Repeat("d", 32), Action: control.GrantActionUpdateCheck, Args: []string{"rootless:alice", "blog"},
			State: control.StationOrderFailed, Reason: control.OrderReasonRefused}}}
	return f
}

func TestControlStackShowsWhatRunsDirectly(t *testing.T) {
	m, _ := directModel(t, i18n.English, demoStackPermHosts(), wideWidth, 120)
	contains(t, m, "direct: restart, restart containers, check for updates, update", "Single actions on stacks are",
		"done: Restart the container shop-db-1 of the stack shop", "failed: Check the stack blog (rootless:alice) for updates",
		"actions on its stacks may be missing", "Older direct actions on stacks are left out")
}

func TestControlStackActionsRunDirectlyWherePermitted(t *testing.T) {
	for _, c := range []struct {
		keys []string
		ask  string
		args []string
	}{
		{keys("ctrl+r", "ctrl+s"), "Restart the stack shop on web.example.org now?",
			[]string{"control", "propose", "restart-stack", "shop", "--engine=system", "--host=web.example.org", "--confirm", "--output", "json", "--direct-only"}},
		{keys("u", "ctrl+s"), "Update the stack shop on web.example.org now?",
			[]string{"control", "propose", "update-stack", "shop", "--engine=system", "--host=web.example.org", "--confirm", "--output", "json", "--direct-only"}},
		{keys("t", "pick:next", "ctrl+s"), "Restart the container shop-db-1 of the stack shop",
			[]string{"control", "propose", "restart-container", "shop", "shop-db-1", "--engine=system", "--host=web.example.org", "--confirm", "--output", "json"}},
		{keys("G", "ctrl+s"), "Check the stack shop on web.example.org for updates now?",
			[]string{"control", "propose", "check-stack", "shop", "--engine=system", "--host=web.example.org", "--confirm", "--output", "json"}},
	} {
		h := demoStackPermHosts()
		m, f := directModel(t, i18n.English, h, wideWidth, 80)
		send(m, c.keys...)
		contains(t, m, c.ask, "It runs directly on web.example.org")
		f.report = `{"state":"done","run":"direct"}`
		send(m, "y")
		if len(f.execs) != 1 || !slices.Equal(f.execs[0].Args[2:], c.args) || len(h.proposed) != 0 {
			t.Fatalf("%v: ran %v, proposed %v", c.keys, f.execs, h.proposed)
		}
		contains(t, m, "Done on web.example.org.")
	}
}

func TestControlStackOutcomes(t *testing.T) {
	for report, want := range map[string]string{
		`{"run":"direct","state":"unclear"}`:                   "Outcome unclear on web.example.org",
		`{"run":"direct","state":"failed","reason":"refused"}`: "refused it when its turn came",
	} {
		h := demoStackPermHosts()
		m, f := directModel(t, i18n.English, h, wideWidth, 80)
		send(m, "ctrl+r", "ctrl+s")
		f.report = report
		send(m, "y")
		contains(t, m, want)
		if len(f.execs) != 1 || len(h.proposed) != 0 {
			t.Fatalf("%s: ran %d, proposed %d", report, len(f.execs), len(h.proposed))
		}
	}
}

func TestControlStackWithoutPermissionIsProposed(t *testing.T) {
	// The host takes the permission back between opening the view and the question.
	gone := demoStackPermHosts()
	gone.fresh = control.StationStackAllowedResult{Stacks: []control.StationStackAllowed{}}
	other := demoStackPermHosts()
	other.allowed = control.StationStackAllowedResult{}
	old := demoStackPermHosts()
	old.allowedErr = &control.Error{Code: control.CodeCoupledUnsupported, Message: "unsupported"}
	for name, h := range map[string]*fakePermHosts{"gone": gone, "other": other, "earlier release": old} {
		m, f := directModel(t, i18n.English, h, wideWidth, 80)
		send(m, "ctrl+r", "ctrl+s")
		contains(t, m, "Propose to web.example.org to restart the stack shop?", "Nothing changes on web.example.org")
		send(m, "y")
		if len(f.execs)+len(f.bgs) != 0 || len(h.proposed) != 1 || h.proposed[0].Stack != "shop" {
			t.Fatalf("%s: ran %v, proposed %v", name, f.execs, h.proposed)
		}
	}
	m, _ := directModel(t, i18n.English, old, wideWidth, 120)
	if strings.Contains(flat(m.render()), "direct:") || strings.Contains(footerLine(m), "restart container") {
		t.Fatalf("a host of an earlier release offers a direct action:\n%s", m.render())
	}
}

func TestControlStackActionsWithoutProposalNeedThePermission(t *testing.T) {
	h := demoStackPermHosts()
	h.allowed = control.StationStackAllowedResult{}
	m, f := directModel(t, i18n.English, h, wideWidth, 80)
	for _, key := range []string{"t", "G"} {
		send(m, key)
		if m.set.form != nil || !strings.Contains(shown(m), "has to allow it first") {
			t.Fatalf("%s: form %v:\n%s", key, m.set.form != nil, m.render())
		}
	}
	gone := demoStackPermHosts()
	gone.fresh = control.StationStackAllowedResult{Stacks: []control.StationStackAllowed{}}
	m, f = directModel(t, i18n.English, gone, wideWidth, 80)
	send(m, "G", "ctrl+s")
	contains(t, m, "Nothing ran on web.example.org", "Nothing was sent")
	if len(f.execs) != 0 || len(gone.proposed) != 0 {
		t.Fatalf("ran %v, proposed %v", f.execs, gone.proposed)
	}
	read := demoStackPermHosts()
	read.res.Hosts[0].Role = "read"
	m, _ = directModel(t, i18n.English, read, wideWidth, 80)
	send(m, "t", "G")
	if m.set.form != nil || read.allowedReads != 0 {
		t.Fatalf("role read: form %v, %d reads", m.set.form != nil, read.allowedReads)
	}
}

func TestControlStackDirectNarrow(t *testing.T) {
	for name, lang := range goldenLangs {
		for size, width := range goldenSizes {
			m, _ := directModel(t, lang, demoStackPermHosts(), width, 44)
			send(m, "ctrl+r", "ctrl+s")
			screen := m.render()
			checkScreen(t, screen, width, 44)
			checkGolden(t, "control.direct.stack."+name+"."+size+".golden", screen+"\n")
		}
	}
}
