package stationrun

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/hostservices"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
	"github.com/castrowithcee/qatlas-host/internal/stationperms"
	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

// netWorld is a world whose orders reach the runner with network. The other runner of the host is local.
type netWorld struct {
	*world
	local *Runner
	files fstest.MapFS
	// upgradable is the invented output of 'apt list --upgradable'.
	upgradable string
	// refuse, when set, is what a recipe finds before it changes anything.
	refuse error
}

const oneSecurityUpdate = "Listing...\ndemo-lib/demo-security 2.0 amd64 [upgradable from: 1.0]\ndemo-tool/demo-updates 3.0 amd64 [upgradable from: 2.0]\n"

func newNetWorld(t *testing.T, groups ...string) *netWorld {
	t.Helper()
	w := &netWorld{world: newWorld(t), files: fstest.MapFS{"etc/os-release": {Data: []byte("ID=debian\n")}}, upgradable: oneSecurityUpdate}
	w.permitGroups(groups...)
	env := pkgmgr.Env{FS: w.files, Now: w.clock, Run: func(_ context.Context, name string, _ ...string) ([]byte, error) {
		if name == "apt" {
			return []byte(w.upgradable), nil
		}
		return nil, nil
	}}
	real := hostchange.NewRegistry()
	if err := hostchange.RegisterRecipeActions(real, hostchange.RecipeHost{Env: env, Services: hostservices.Reader{Exec: w.show}, Recipes: recipes.Default()}); err != nil {
		t.Fatal(err)
	}
	registry := hostchange.NewRegistry()
	if err := hostchange.RegisterPackageActions(registry, env); err != nil {
		t.Fatal(err)
	}
	for _, id := range stationperms.Actions(stationperms.GroupRecipes) {
		if err := registry.Register(w.recipe(real, id)); err != nil {
			t.Fatal(err)
		}
	}
	w.local = w.runner
	net := *w.runner
	net.Network, net.Packages = true, env
	net.Changes = func(j *hostchange.Journal, station string) *hostchange.Runner {
		return &hostchange.Runner{Registry: registry, Journal: j, Exec: w, Now: w.clock, Station: station}
	}
	w.runner = &net
	return w
}

// recipe is a recipe action with the check of the arguments of the real one and one invented command, since what the real
// one does lies in files of the host.
func (w *netWorld) recipe(real *hostchange.Registry, id string) hostchange.Definition {
	d, _ := real.Lookup(id)
	return hostchange.Definition{ID: id, Plan: func(args []string, secret []byte) (hostchange.Plan, error) {
		if _, err := d.Plan(args, secret); err != nil {
			return hostchange.Plan{}, err
		}
		return hostchange.Plan{Sentence: "Invented.", NotReversible: "invented", Commands: []hostchange.Command{{Argv: append([]string{id}, args...)}},
			Capture: func(context.Context) (json.RawMessage, error) { return nil, w.refuse }}, nil
	}}
}

func (w *netWorld) permitGroups(groups ...string) {
	var list []stationperms.Permission
	for _, g := range groups {
		list = append(list, stationperms.Permission{Station: "desk", Key: pairings.Fingerprint(w.keys["desk"]), Group: g})
	}
	w.permit(list...)
}

// outcome is what the control station gets to know, which the runner without network answers.
func (w *netWorld) outcome(number string) (s State) {
	w.t.Helper()
	raw, _ := json.Marshal(request{Task: TaskState, Station: "desk", Number: number})
	resp, _ := w.local.serve(w.t.Context(), strings.NewReader(string(raw)))
	if resp.Error != "" || json.Unmarshal(resp.Result, &s) != nil {
		w.t.Fatalf("state: %+v", resp)
	}
	return s
}

func (w *netWorld) ends(name string, want State, action string, args ...string) {
	w.t.Helper()
	data, number := w.order("desk", action, args...)
	if code := w.send(data); code != "" {
		w.t.Errorf("%s: code %q", name, code)
		return
	}
	want.Number = number
	if got := w.outcome(number); !reflect.DeepEqual(got, want) {
		w.t.Errorf("%s: %+v, want %+v", name, got, want)
	}
	res, err := w.local.list("desk")
	list := res.Orders
	if err != nil || len(list) == 0 {
		w.t.Fatalf("%s: list %+v, %v", name, list, err)
	}
	listed := State{Number: list[0].Number, State: list[0].State, Reason: list[0].Reason, Ports: list[0].Ports, RestartNeeded: list[0].RestartNeeded}
	if !reflect.DeepEqual(listed, want) {
		w.t.Errorf("%s: listed %+v, want %+v", name, listed, want)
	}
	w.pass(minGap)
}

func TestEachRunnerRunsTheActionsOfItsOwnGroupsOnly(t *testing.T) {
	w := newNetWorld(t, stationperms.Groups()...)
	data, _ := w.restart(web)
	w.refused("a restart at the runner with network", data, control.CodeOrderUnavailable)
	code, _ := w.ask(request{Task: TaskOpen})
	if code != control.CodeOrderInvalid {
		t.Errorf("a question at the runner with network: %q", code)
	}
	w.runner = w.local
	for _, o := range [][]string{{hostchange.ActionPackagesUpgrade}, {hostchange.ActionRecipeInstall, "tmux"}} {
		data, _ := w.order("desk", o[0], o[1:]...)
		w.refused(o[0]+" at the runner without network", data, control.CodeOrderUnavailable)
	}
}

func TestAnOrderGoesToTheRunnerOfItsAction(t *testing.T) {
	w := newNetWorld(t, stationperms.Groups()...)
	client := Client{NetSocket: w.socket().Socket}
	w.runner = w.local
	client.Socket = w.socket().Socket
	for _, o := range [][]string{{hostchange.ActionServiceRestart, web}, {hostchange.ActionPackagesRefresh}, {hostchange.ActionRecipeInstall, "tmux"}} {
		data, number := w.order("desk", o[0], o[1:]...)
		// The other runner would refuse the action.
		if s, err := client.Run(t.Context(), "desk", data, nil); err != nil || s.Number != number {
			t.Errorf("%s: %+v, %v", o[0], s, err)
		}
		testwait.Until(t, 5*time.Second, "the end of the order", func() bool { return w.outcome(number).State == stateDone })
	}
	client.NetSocket += "-none"
	data, _ := w.order("desk", hostchange.ActionPackagesRefresh)
	if _, err := client.Run(t.Context(), "desk", data, nil); !errors.Is(err, ErrNotSent) {
		t.Errorf("a host without the runner with network: %v", err)
	}
}

func TestAPermissionForServicesAllowsNoUpdateAndNoRecipe(t *testing.T) {
	w := newNetWorld(t, stationperms.GroupServices)
	for _, g := range []string{stationperms.GroupUpdates, stationperms.GroupRecipes} {
		for _, action := range stationperms.Actions(g) {
			data, _ := w.order("desk", action, "tmux")
			w.refused(action, data, control.CodeOrderNotPermitted)
		}
	}
	w.permitGroups(stationperms.GroupUpdates)
	data, _ := w.order("desk", hostchange.ActionRecipeInstall, "tmux")
	w.refused("a recipe with the group of the updates", data, control.CodeOrderNotPermitted)
}

func TestUpdatesRunAndTellThatARestartIsNeeded(t *testing.T) {
	w := newNetWorld(t, stationperms.GroupUpdates)
	w.ends("refresh", State{State: stateDone}, hostchange.ActionPackagesRefresh)
	w.ends("upgrade", State{State: stateDone}, hostchange.ActionPackagesUpgrade)
	w.files["run/reboot-required"] = &fstest.MapFile{Data: []byte("yes\n")}
	w.ends("security", State{State: stateDone, RestartNeeded: true}, hostchange.ActionPackagesUpgradeSecurity)
	if got := w.commands(); !strings.Contains(got, "demo-lib") || strings.Contains(got, "demo-tool") || strings.Contains(got, "reboot") {
		t.Errorf("ran %q", got)
	}
	ran := w.commands()
	w.ends("security of a package without one", State{State: stateFailed, Reason: control.OrderReasonRefused, RestartNeeded: true},
		hostchange.ActionPackagesUpgradeSecurity, "demo-tool")
	w.upgradable = "Listing...\n"
	w.ends("no security update", State{State: stateDone, Reason: control.OrderReasonNothing, RestartNeeded: true}, hostchange.ActionPackagesUpgradeSecurity)
	if got := w.commands(); got != ran {
		t.Errorf("ran %q", got)
	}
	for _, o := range [][]string{{hostchange.ActionPackagesRefresh, "demo-tool"}, {hostchange.ActionPackagesUpgrade, "--option"}, {hostchange.ActionPackagesUpgradeSecurity, "--option"}} {
		data, _ := w.order("desk", o[0], o[1:]...)
		w.refused(strings.Join(o, " "), data, control.CodeOrderInvalid)
	}
}

func TestOnlyARecipeOfTheListRunsAndItNamesItsPorts(t *testing.T) {
	w := newNetWorld(t, stationperms.GroupRecipes)
	w.ends("tool", State{State: stateDone}, hostchange.ActionRecipeInstall, "tmux")
	ports := []string{"80/tcp", "443/tcp"}
	w.ends("proxy", State{State: stateDone, Ports: ports}, hostchange.ActionRecipeInstall, "caddy", "acme-email=")
	w.ends("settings", State{State: stateDone, Ports: ports}, hostchange.ActionRecipeConfigure, "caddy", "acme-email=")
	if strings.Contains(w.commands(), "firewall") {
		t.Errorf("ran %q", w.commands())
	}
	for _, c := range []struct {
		name, action, want string
		args               []string
	}{
		{"nothing named", hostchange.ActionRecipeInstall, control.CodeOrderNeedsApproval, nil},
		{"unknown recipe", hostchange.ActionRecipeInstall, control.CodeOrderNeedsApproval, []string{"demo-none"}},
		{"recipe with a secret", hostchange.ActionRecipeInstall, control.CodeOrderNeedsApproval, []string{"tailscale"}},
		{"secret in the settings", hostchange.ActionRecipeInstall, control.CodeOrderNeedsApproval, []string{"tailscale", "auth-key=example"}},
		{"recipe of the firewall", hostchange.ActionRecipeInstall, control.CodeOrderNeedsApproval, []string{"docker"}},
		{"bans", hostchange.ActionRecipeConfigure, control.CodeOrderNeedsApproval, []string{"fail2ban"}},
		{"setting no recipe has", hostchange.ActionRecipeInstall, control.CodeOrderInvalid, []string{"caddy", "password=example"}},
		{"bad value", hostchange.ActionRecipeInstall, control.CodeOrderInvalid, []string{"caddy", "acme-email=no address"}},
		{"no key and value", hostchange.ActionRecipeInstall, control.CodeOrderInvalid, []string{"caddy", "acme-email"}},
		{"setting twice", hostchange.ActionRecipeInstall, control.CodeOrderInvalid, []string{"caddy", "acme-email=", "acme-email="}},
		{"option", hostchange.ActionRecipeInstall, control.CodeOrderNeedsApproval, []string{"caddy", hostchange.OptionReplaceChanged + "0"}},
		{"setting left out", hostchange.ActionRecipeConfigure, control.CodeOrderNeedsApproval, []string{"caddy"}},
	} {
		data, _ := w.order("desk", c.action, c.args...)
		w.refused(c.name, data, c.want)
	}
}

func TestAFileChangedByHandStopsARecipeWithAWordOnly(t *testing.T) {
	w := newNetWorld(t, stationperms.GroupRecipes)
	w.refuse = &hostchange.RefusedError{Msg: "changed: /srv/secret-path", Changed: []hostchange.FileChange{{Path: "/srv/secret-path"}}}
	ports := []string{"80/tcp", "443/tcp"}
	w.ends("changed", State{State: stateFailed, Reason: control.OrderReasonChanged, Ports: ports}, hostchange.ActionRecipeInstall, "caddy")
	w.refuse = hostchange.Refusef("no: /srv/secret-path")
	w.ends("refused", State{State: stateFailed, Reason: control.OrderReasonRefused, Ports: ports}, hostchange.ActionRecipeInstall, "caddy")
	w.refuse = errors.New("no: /srv/secret-path")
	w.ends("failed", State{State: stateFailed, Ports: ports}, hostchange.ActionRecipeInstall, "caddy")
	if w.commands() != "" {
		t.Errorf("ran %q", w.commands())
	}
}

// Both runners and a change by hand take the lock of the one journal.
func TestTheRunnersNeverChangeTheHostAtTheSameTime(t *testing.T) {
	w := newNetWorld(t, stationperms.Groups()...)
	release := make(chan struct{})
	w.onRun = func(context.Context) error { <-release; return nil }
	data, number := w.order("desk", hostchange.ActionRecipeInstall, "tmux")
	raw, _ := json.Marshal(request{Task: TaskRun, Station: "desk", Order: data})
	resp, run := w.runner.serve(t.Context(), strings.NewReader(string(raw)))
	if resp.Error != "" {
		t.Fatal(resp.Error)
	}
	done := make(chan struct{})
	go func() { defer close(done); run() }()
	w.runner.LockWait, w.local.LockWait = time.Millisecond, time.Millisecond
	w.runner = w.local
	restart, _ := w.restart(web)
	if code := w.send(restart); code != control.CodeOrderBusy {
		t.Errorf("a restart during an install: %q", code)
	}
	j, err := w.local.Journal()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := j.LockWithin(time.Millisecond); !errors.Is(err, hostchange.ErrBusy) {
		t.Errorf("a change by hand during an install: %v", err)
	}
	close(release)
	<-done
	testwait.Until(t, 5*time.Second, "the end of the order", func() bool { return w.outcome(number).State == stateDone })
	if code := w.send(restart); code != "" {
		t.Errorf("a restart after the install: %q", code)
	}
}

func TestSettingsOfAnOrderStayInTheFilesOfRoot(t *testing.T) {
	w := newNetWorld(t, stationperms.GroupRecipes)
	data, number := w.order("desk", hostchange.ActionRecipeInstall, "caddy", "acme-email=")
	if code := w.send(data); code != "" {
		t.Fatal(code)
	}
	info, err := os.Stat(filepath.Join(w.local.Records.Dir, number+".json"))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("%v, %v", info, err)
	}
	open, err := w.local.Records.Open()
	if err != nil || len(open) != 1 || !slices.Equal(open[0].Args, []string{"caddy", "acme-email="}) {
		t.Errorf("%+v, %v", open, err)
	}
}
