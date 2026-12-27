package tui

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/controlview"
)

var (
	_ controlview.Permitter = (*HostChannel)(nil)
	_ controlview.Permitter = (*fakePermHosts)(nil)
)

// fakePermHosts is a host that also answers what it permits and which orders it keeps.
type fakePermHosts struct {
	*fakeHosts
	perms     control.StationPermissionsResult
	permsErr  error
	orders    []control.StationOrder
	ordersErr error
	// allowed and stacks are what the host permits and keeps on its stacks.
	allowed, fresh control.StationStackAllowedResult
	allowedErr     error
	allowedReads   int
	stacks         control.StationStackOrdersResult
}

// ControlStackAllowed answers allowed to the first question and fresh, where set, to every later one.
func (f *fakePermHosts) ControlStackAllowed(context.Context, string) (control.StationStackAllowedResult, error) {
	f.allowedReads++
	if f.allowedReads > 1 && f.fresh.Stacks != nil {
		return f.fresh, f.allowedErr
	}
	return f.allowed, f.allowedErr
}

func (f *fakePermHosts) ControlStackOrders(context.Context, string) (control.StationStackOrdersResult, error) {
	return f.stacks, nil
}

const demoStationKey = "SHA256:ZyXwVu9876543210ZyXwVu9876543210ZyXwVu98765"

func (f *fakePermHosts) ControlPermissions(context.Context, string) (control.StationPermissionsResult, error) {
	return f.perms, f.permsErr
}

func (f *fakePermHosts) ControlStationKey(context.Context, string) (control.ControlStationKeyResult, error) {
	return control.ControlStationKeyResult{KeyFingerprint: demoStationKey}, nil
}

func (f *fakePermHosts) ControlOrders(context.Context, string) (control.StationOrdersResult, error) {
	return control.StationOrdersResult{Orders: f.orders}, f.ordersErr
}

// demoPermHosts permits the restart of services and keeps one order in every state.
func demoPermHosts() *fakePermHosts {
	f := &fakePermHosts{fakeHosts: demoProposeHosts(), perms: control.StationPermissionsResult{Groups: []control.StationPermission{
		{Group: "services", Actions: []string{"service.restart"}}}}}
	for i, state := range []string{control.StationOrderRunning, control.StationOrderDone, control.StationOrderFailed, control.StationOrderUnclear} {
		f.orders = append(f.orders, control.StationOrder{Number: strings.Repeat("a", 31) + string(rune('0'+i)), Action: "service.restart",
			Args: []string{"demo-app.service"}, State: state, Started: at(28, 9, 4-i)})
	}
	return f
}

// demoAllPermHosts permits every group and keeps one order of each kind that ended with more than a state.
func demoAllPermHosts() *fakePermHosts {
	f := &fakePermHosts{fakeHosts: demoProposeHosts(), perms: control.StationPermissionsResult{Groups: []control.StationPermission{
		{Group: "services", Actions: []string{"service.restart"}},
		{Group: "updates", Actions: []string{"packages.refresh", "packages.upgrade", "packages.upgrade-security"}},
		{Group: "recipes", Actions: []string{"recipe.install", "recipe.configure"}}}}}
	for i, o := range []control.StationOrder{
		{Action: "packages.upgrade", State: control.StationOrderDone, RestartNeeded: true},
		{Action: "packages.upgrade-security", State: control.StationOrderDone, Reason: control.OrderReasonNothing},
		{Action: "recipe.install", Args: []string{"caddy", "acme-email="}, State: control.StationOrderDone, Ports: []string{"80/tcp", "443/tcp"}},
		{Action: "recipe.configure", Args: []string{"caddy", "acme-email="}, State: control.StationOrderFailed, Reason: control.OrderReasonChanged, Ports: []string{"80/tcp", "443/tcp"}},
	} {
		o.Number, o.Started = strings.Repeat("b", 31)+string(rune('0'+i)), at(28, 9, 4-i)
		f.orders = append(f.orders, o)
	}
	return f
}

func directModel(t *testing.T, lang i18n.Lang, h HostsReader, width, rows int) (*Model, *fakeRoot) {
	t.Helper()
	m := newTestModel(t, lang, demoBackend(), width, rows)
	m.euid = func() int { return 1000 }
	f := &fakeRoot{}
	m.root = f.hook()
	m.hosts, m.ctl.on = h, true
	send(m, "go:control")
	send(m, "enter")
	return m, f
}

func askRestart(m *Model) {
	send(m, seq(keys("S"), typed("demo-app.service"), keys("ctrl+s"))...)
}

func TestControlDirectRunsThroughSudoAfterTheQuestion(t *testing.T) {
	h := demoPermHosts()
	m, f := directModel(t, i18n.English, h, wideWidth, 80)
	contains(t, m, "These run directly", "restart services", demoStationKey, "Direct actions:", "done: Restart the service demo-app.service")
	askRestart(m)
	contains(t, m, "Restart the service demo-app.service on web.example.org", "It runs directly on web.example.org", "sudo qhost control propose restart-service")
	f.report = `{"state":"done","run":"direct"}`
	send(m, "y")
	want := []string{"control", "propose", "restart-service", "demo-app.service", "--host=web.example.org", "--confirm", "--output", "json"}
	if len(f.execs) != 1 || !slices.Equal(f.execs[0].Args[2:], want) || len(h.proposed) != 0 {
		t.Fatalf("ran %v, proposed %v", f.execs, h.proposed)
	}
	contains(t, m, "Done on web.example.org.")
}

func TestControlDirectSaysWhatElseHappened(t *testing.T) {
	for report, want := range map[string]string{
		`{"run":"proposal","state":"open"}`:     "Nothing ran directly",
		`{"run":"direct","state":"unclear"}`:    "Outcome unclear on web.example.org",
		`{"run":"direct","state":"failed"}`:     "The action failed on web.example.org.",
		`{"run":"direct","state":"running"}`:    "still running on web.example.org",
		`{"run":"direct","state":"surprising"}`: "Outcome unclear",
	} {
		m, f := directModel(t, i18n.English, demoPermHosts(), wideWidth, 80)
		askRestart(m)
		f.report = report
		send(m, "y")
		contains(t, m, want)
	}
}

func TestControlDirectAnnouncedProposalNeverRuns(t *testing.T) {
	older := demoPermHosts()
	older.permsErr = &control.Error{Code: control.CodeCoupledUnsupported, Message: "unsupported"}
	older.ordersErr = older.permsErr
	none := demoPermHosts()
	none.perms = control.StationPermissionsResult{}
	for name, h := range map[string]*fakePermHosts{"older host": older, "nothing permitted": none} {
		m, f := directModel(t, i18n.English, h, wideWidth, 80)
		contains(t, m, "Every action becomes a proposal.")
		askRestart(m)
		contains(t, m, "Propose to web.example.org to restart", "Nothing changes on web.example.org")
		send(m, "y")
		if len(f.execs)+len(f.bgs) != 0 || len(h.proposed) != 1 {
			t.Fatalf("%s: ran %v, proposed %v", name, f.execs, h.proposed)
		}
	}
}

func TestGoldenControlDirect(t *testing.T) {
	for name, lang := range goldenLangs {
		for size, width := range goldenSizes {
			for prefix, c := range map[string]struct {
				hosts func() *fakePermHosts
				keys  []string
			}{
				"control.host.permissions":  {demoPermHosts, keys("end")},
				"control.direct.ask":        {demoPermHosts, seq(keys("S"), typed("demo-app.service"), keys("ctrl+s"))},
				"control.host.permits.all":  {demoAllPermHosts, keys("end")},
				"control.direct.updates":    {demoAllPermHosts, keys("I")},
				"control.direct.recipe":     {demoAllPermHosts, chooseRecipe("borg", false)},
				"control.direct.recipe.set": {demoAllPermHosts, seq(chooseRecipe("caddy", true), keys("ctrl+s"))},
				"control.direct.recipe.ask": {demoAllPermHosts, seq(chooseRecipe("caddy", true), keys("ctrl+s", "ctrl+s"))},
			} {
				t.Run(prefix+"."+name+"."+size, func(t *testing.T) {
					m, _ := directModel(t, lang, c.hosts(), width, 44)
					send(m, c.keys...)
					screen := m.render()
					checkScreen(t, screen, width, 44)
					checkGolden(t, prefix+"."+name+"."+size+".golden", screen+"\n")
				})
			}
		}
	}
}
