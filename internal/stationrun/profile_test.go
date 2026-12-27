package stationrun

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/firstsetup"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
	"github.com/castrowithcee/qatlas-host/internal/host/profileoffer"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/stationperms"
)

// profileWorld is a netWorld that differs from everything a profile can want. Its runner knows every action of the host,
// so only the list of the direct changes keeps one from running.
type profileWorld struct {
	*netWorld
	facts firstsetup.Facts
	area  []string
	// admin is the entry of the block admin.
	admin string
}

func newProfileWorld(t *testing.T) *profileWorld {
	t.Helper()
	w := &profileWorld{netWorld: newNetWorld(t, stationperms.GroupProfiles), area: []string{"deploy"},
		facts: firstsetup.Facts{Bans: true, Backend: "apt", Recipes: map[string]recipe.Detection{}}}
	w.admin = "admin: {user: demo, keys: [\"" + strings.TrimSpace(string(ssh.MarshalAuthorizedKey(signer(t).PublicKey()))) + "\"]}\n"
	real, all := hostchange.Default(), hostchange.NewRegistry()
	for _, id := range real.IDs() {
		if err := all.Register(w.invented(real, id)); err != nil {
			t.Fatal(err)
		}
	}
	w.runner.Profile = profileoffer.Host{Dir: t.TempDir(), Registry: all, Env: w.env()}
	w.runner.Changes = func(j *hostchange.Journal, station string) *hostchange.Runner {
		return &hostchange.Runner{Registry: all, Journal: j, Exec: w, Now: w.clock, Station: station}
	}
	// Whatever a test does, no order changes who reaches the host.
	t.Cleanup(func() {
		for _, e := range w.entries() {
			if e.Action != hostchange.ActionProfileReceive && !slices.Contains(profileoffer.DirectActions(), e.Action) {
				t.Errorf("the runner ran %s", e.Action)
			}
		}
		for _, c := range strings.Split(w.commands(), "|") {
			for _, bad := range []string{"user.", "ssh.", "firewall.", "docker", "tailscale", "wireguard", "crowdsec", hostchange.OptionEnableDeploy} {
				if strings.Contains(c, bad) {
					t.Errorf("the runner ran %q", c)
				}
			}
		}
	})
	return w
}

// invented is an action with one invented command in place of the real ones. Those of a recipe and a profile check their
// arguments as the real ones do.
func (w *profileWorld) invented(real *hostchange.Registry, id string) hostchange.Definition {
	d, _ := real.Lookup(id)
	plan := d.Plan
	return hostchange.Definition{ID: id, WantsSecret: d.WantsSecret, PreviewSecret: d.PreviewSecret, Plan: func(args []string, secret []byte) (hostchange.Plan, error) {
		if id == hostchange.ActionProfileReceive || id == hostchange.ActionRecipeInstall {
			if _, err := plan(args, secret); err != nil {
				return hostchange.Plan{}, err
			}
		}
		p := hostchange.Plan{Sentence: "Invented.", NotReversible: "invented", Commands: []hostchange.Command{{Argv: append([]string{id}, args...)}}}
		if id == hostchange.ActionSSHPort || id == hostchange.ActionFirewallEnable {
			p.RevertAfter = 10 * time.Minute
		}
		return p, nil
	}}
}

func (w *profileWorld) env() profile.Env {
	return profile.Env{Root: true,
		Admin: func(context.Context) (profile.AdminPlanner, error) {
			return func(user string, keys []string) (profile.AdminNeed, error) {
				return profile.AdminNeed{User: user, NoUser: true, Steps: []profile.Step{{Action: hostchange.ActionUserCreate, Args: []string{user, hostchange.OptionAdmin}, Keys: keys, Password: true}}}, nil
			}, nil
		},
		SSH: func(context.Context) (profile.SSHPlanner, error) {
			return func(profile.SSHWant) (profile.SSHNeed, error) {
				return profile.SSHNeed{Differences: []string{profile.SSHNotHardened}, Steps: []profile.Step{{Action: hostchange.ActionSSHHarden}, {Action: hostchange.ActionSSHPort, Args: []string{"2222"}}}}, nil
			}, nil
		},
		Firewall: func(context.Context, profile.SSHWant) (profile.FirewallPlanner, error) {
			return func([]profile.FirewallPort) profile.FirewallNeed {
				return profile.FirewallNeed{Differences: []string{profile.FirewallOff}, Steps: []profile.Step{{Action: hostchange.ActionFirewallEnable}}}
			}, nil
		},
		Updates: func(context.Context) (pkgmgr.AutoUpdates, error) { return pkgmgr.AutoUpdates{Supported: true}, nil },
		SetUpUpdates: func(_ context.Context, have pkgmgr.AutoUpdates) (profile.Step, error) {
			a := firstsetup.State{Facts: firstsetup.Facts{Auto: have}}.AutoAction([]string{"mon"}, 120, "UTC")
			return profile.Step{Action: a.ID, Args: a.Args}, nil
		},
		Recipes: func(context.Context) (profile.RecipePlanner, error) {
			return func(names []string) (out []profile.RecipeNeed, err error) {
				changes, err := firstsetup.State{Facts: w.facts}.PlanRecipes(names)
				for _, c := range changes {
					out = append(out, profile.RecipeNeed{Recipe: c.Recipe, TakeOver: c.TakeOver, Open: c.Open, Step: profile.Step{Action: c.Action.ID, Args: c.Action.Args}})
				}
				return out, err
			}, nil
		},
		Areas: func(context.Context) (profile.AreaPlanner, error) {
			return func([]string) ([]profile.AreaNeed, error) {
				return []profile.AreaNeed{{Area: "deploy", Step: profile.Step{Action: hostchange.ActionAreaOn, Args: w.area}}}, nil
			}, nil
		},
	}
}

func (w *profileWorld) entries() []hostchange.Entry {
	w.t.Helper()
	j, err := w.runner.Journal()
	if err != nil {
		w.t.Fatal(err)
	}
	list, err := j.List()
	if err != nil {
		w.t.Fatal(err)
	}
	return list
}

// assignOrder is an order that gives the layer role the profile text.
func (w *profileWorld) assignOrder(text string) (request, string) {
	data, number := w.order("desk", hostchange.ActionProfileReceive, control.StationProfileOrderArgs("role", text)...)
	return request{Task: TaskRun, Station: "desk", Order: data, Profile: []byte(text)}, number
}

// notRun sends req and wants the code and that nothing was run or stored.
func (w *profileWorld) notRun(name string, req request, want string) {
	w.t.Helper()
	if code, _ := w.ask(req); code != want {
		w.t.Errorf("%s: code %q, want %q", name, code, want)
	}
	if orders, err := w.local.Records.List("desk"); err != nil || len(orders) != 0 || w.commands() != "" {
		w.t.Errorf("%s: stored %+v, %v, ran %q", name, orders, err, w.commands())
	}
}

const (
	profileHead   = "format: 1\n"
	directBlocks  = "updates: {automatic: true}\nrecipes: [tmux, mc]\nareas: [deploy]\n"
	accessBlocks  = "ssh: {harden: true, port: 2222}\nfirewall: {ports: []}\n"
	autoCommand   = "updates.auto-setup security no-reboot mon 02:00 UTC install"
	assignCommand = "profile.receive role desk"
)

func TestAProfileIsAssignedAndOnlyWhatNeedsNoApprovalIsMade(t *testing.T) {
	setup := []string{"deploy", hostchange.OptionEnableDeploy}
	for _, c := range []struct {
		name, text string
		tweak      func(w *profileWorld)
		want       control.StationProfileRun
		ran        []string
	}{
		{"direct parts", directBlocks, nil, control.StationProfileRun{Aligned: 4}, []string{autoCommand, "recipe.install tmux", "recipe.install mc", "area.on deploy"}},
		{"access only", accessBlocks, nil, control.StationProfileRun{Waiting: 3}, nil},
		{"mixed", "ADMIN" + accessBlocks + directBlocks, nil, control.StationProfileRun{Aligned: 4, Waiting: 4}, []string{autoCommand, "recipe.install tmux", "recipe.install mc", "area.on deploy"}},
		{"nothing wanted", "", nil, control.StationProfileRun{}, nil},
		{"recipe with a secret", "recipes: [tailscale, tmux]\n", nil, control.StationProfileRun{Aligned: 1, Waiting: 1}, []string{"recipe.install tmux"}},
		{"recipe that makes a secret", "recipes: [crowdsec]\n", nil, control.StationProfileRun{Waiting: 1}, nil},
		{"recipes with access", "recipes: [docker, wireguard, tmux]\n", nil, control.StationProfileRun{Aligned: 1, Waiting: 2}, []string{"recipe.install tmux"}},
		{"setup of the deploy service", "areas: [deploy]\n", func(w *profileWorld) { w.area = setup }, control.StationProfileRun{Waiting: 1}, nil},
		{"tool that is there", "recipes: [tmux]\n", func(w *profileWorld) { w.facts.Recipes["tmux"] = recipe.Detection{Status: recipe.Foreign} },
			control.StationProfileRun{Waiting: 1}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newProfileWorld(t)
			if c.tweak != nil {
				c.tweak(w)
			}
			req, number := w.assignOrder(profileHead + strings.Replace(c.text, "ADMIN", w.admin, 1))
			if code, _ := w.ask(req); code != "" {
				t.Fatal(code)
			}
			if got := w.outcome(number); !reflect.DeepEqual(got, State{Number: number, State: stateDone, Profile: &c.want}) {
				t.Errorf("%+v, %+v", got, got.Profile)
			}
			if got, want := w.commands(), strings.Join(append([]string{assignCommand}, c.ran...), "|"); got != want {
				t.Errorf("ran %q, want %q", got, want)
			}
			open, err := w.local.open()
			if err != nil || len(open.Outcomes) != 1 || len(open.Outcomes[0].Profile.Steps) != len(c.ran) {
				t.Fatalf("%+v, %v", open, err)
			}
			for _, s := range open.Outcomes[0].Profile.Steps {
				if j, err := w.runner.Journal(); err != nil {
					t.Error(err)
				} else if e, err := j.Get(s.JournalID); err != nil || e.Action != s.Action || e.Station != "desk" || s.Result != hostchange.ResultApplied {
					t.Errorf("step %+v, entry %+v, %v", s, e, err)
				}
			}
		})
	}
}

// The world itself fails a test whose runner ran an action of an administrator, SSH or the firewall.
func TestNoProfileMakesAChangeOfAccess(t *testing.T) {
	w := newProfileWorld(t)
	w.runner.Log = nil
	blocks := []string{w.admin, "ssh: {harden: true, port: 2222}\n", "firewall: {ports: []}\n",
		"updates: {automatic: true}\nrecipes: [docker, fail2ban, crowdsec, wireguard, tailscale, tmux]\nareas: [deploy]\n"}
	for set := range 1 << len(blocks) {
		text := profileHead
		for i, b := range blocks {
			if set&(1<<i) != 0 {
				text += b
			}
		}
		req, number := w.assignOrder(text)
		if code, _ := w.ask(req); code != "" {
			t.Fatalf("%d: %s", set, code)
		}
		if got := w.outcome(number); got.State != stateDone || (got.Profile.Waiting > 0) != (set > 0) {
			t.Errorf("%d: %+v, %+v", set, got, got.Profile)
		}
		w.pass(time.Second)
	}
}

func TestAProfileThatIsNotTheSignedOneIsNotLookedAt(t *testing.T) {
	w := newProfileWorld(t)
	text := profileHead + directBlocks
	req, _ := w.assignOrder(text)
	other := req
	other.Profile = []byte(text + "# more\n")
	w.notRun("another text", other, control.CodeOrderInvalid)
	other.Profile = nil
	w.notRun("no text", other, control.CodeOrderInvalid)
	for name, args := range map[string][]string{"no checksum": {"role"}, "no layer": nil, "one more": append(control.StationProfileOrderArgs("role", text), "x"),
		"unknown layer": control.StationProfileOrderArgs("demo", text)} {
		other.Order, _ = w.order("desk", hostchange.ActionProfileReceive, args...)
		other.Profile = []byte(text)
		w.notRun(name, other, control.CodeOrderInvalid)
	}
	for name, text := range map[string]string{"unknown recipe": "format: 1\nrecipes: [demo-none]\n", "control character": "format: 1\n# \x1b[2J\n",
		"password": "format: 1\nadmin: {user: demo, password: example}\n", "larger than a profile": "format: 1\n#" + strings.Repeat("x", profile.MaxBytes),
		"larger than a request": strings.Repeat("x", maxProfileRequest)} {
		bad, _ := w.assignOrder(text)
		w.notRun(name, bad, control.CodeOrderInvalid)
	}
	w.permitGroups(stationperms.Groups()...)
	other.Order, _ = w.order("desk", hostchange.ActionRecipeInstall, "tmux")
	w.notRun("a text beside another order", other, control.CodeOrderInvalid)
	w.runner = w.local
	other.Order, _ = w.restart(web)
	w.notRun("a text at the other runner", other, control.CodeOrderInvalid)
	w.notRun("a text beside a question", request{Task: TaskList, Station: "desk", Profile: []byte("x")}, control.CodeOrderInvalid)
}

func TestTheLargestProfileFitsIntoARequest(t *testing.T) {
	w := newProfileWorld(t)
	text := profileHead + "#" + strings.Repeat("x", profile.MaxBytes-len(profileHead)-2) + "\n"
	req, number := w.assignOrder(text)
	client := Client{NetSocket: w.socket().Socket}
	if s, err := client.Run(t.Context(), "desk", req.Order, req.Profile); err != nil || s.Number != number {
		t.Errorf("%+v, %v", s, err)
	}
}

func TestAProfileNeedsThePermissionOfItsGroup(t *testing.T) {
	w := newProfileWorld(t)
	req, _ := w.assignOrder(profileHead + directBlocks)
	own := slices.DeleteFunc(stationperms.Groups(), func(g string) bool { return g == stationperms.GroupProfiles })
	w.permitGroups(own...)
	w.notRun("the groups an own server had before", req, control.CodeOrderNotPermitted)
	if list, err := stationperms.Read(w.gate.Permissions, w.gate.Owner); err != nil || len(list) != len(own) {
		t.Errorf("stored %+v, %v", list, err)
	}
	w.permitGroups()
	w.notRun("taken back", req, control.CodeOrderNotPermitted)
	w.permit(stationperms.Permission{Station: "desk", Key: pairings.Fingerprint(w.keys["desk"]), Group: stationperms.GroupProfiles, Expires: "2030-01-01"})
	w.notRun("expired", req, control.CodeOrderNotPermitted)
	w.permitGroups(stationperms.GroupProfiles)
	data, _ := w.order("desk", hostchange.ActionRecipeInstall, "tmux")
	w.notRun("a recipe of its own with the group of the profiles", request{Task: TaskRun, Station: "desk", Order: data}, control.CodeOrderNotPermitted)
	data, _ = w.order("desk", hostchange.ActionAreaOn, "deploy")
	w.notRun("a step of a profile on its own", request{Task: TaskRun, Station: "desk", Order: data}, control.CodeOrderNotPermitted)
}

func TestAProfileWaitsForAChangeWithADeadline(t *testing.T) {
	w := newProfileWorld(t)
	j, err := w.runner.Journal()
	if err != nil {
		t.Fatal(err)
	}
	res, err := w.runner.Changes(j, "").Apply(t.Context(), hostchange.ActionAreaOn, []string{"deploy"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	res.Entry.RevertAt = w.clock().Add(10 * time.Minute)
	if err := j.Write(res.Entry); err != nil {
		t.Fatal(err)
	}
	w.ran = nil
	req, _ := w.assignOrder(profileHead + directBlocks)
	w.notRun("a change that waits", req, control.CodeOrderBusy)
	res.Entry.ConfirmedAt = w.clock()
	if err := j.Write(res.Entry); err != nil {
		t.Fatal(err)
	}
	if code, _ := w.ask(req); code != "" {
		t.Errorf("after the confirmation: %q", code)
	}
}

func TestAStepThatFailsEndsTheRunAndWhatWasMadeStays(t *testing.T) {
	w := newProfileWorld(t)
	w.onRun = func(context.Context) error {
		if strings.HasSuffix(w.commands(), "recipe.install tmux") {
			return errors.New("/srv/secret-path is full")
		}
		return nil
	}
	req, number := w.assignOrder(profileHead + accessBlocks + directBlocks)
	if code, _ := w.ask(req); code != "" {
		t.Fatal(code)
	}
	if got := w.outcome(number); !reflect.DeepEqual(got, State{Number: number, State: stateFailed, Profile: &control.StationProfileRun{Aligned: 1, Waiting: 3, Open: 3}}) {
		t.Errorf("%+v, %+v", got, got.Profile)
	}
	if got := w.commands(); got != assignCommand+"|"+autoCommand+"|recipe.install tmux" {
		t.Errorf("ran %q", got)
	}
}

func TestAProfileThatIsNotAssignedChangesNothing(t *testing.T) {
	w := newProfileWorld(t)
	w.onRun = func(context.Context) error { return errors.New("no space") }
	req, number := w.assignOrder(profileHead + directBlocks)
	if code, _ := w.ask(req); code != "" {
		t.Fatal(code)
	}
	if got := w.outcome(number); !reflect.DeepEqual(got, State{Number: number, State: stateFailed}) || w.commands() != assignCommand {
		t.Errorf("%+v, ran %q", got, w.commands())
	}
}

func TestAProfileBrokenOffInTheMiddleIsUnclearAndNeverRunsAgain(t *testing.T) {
	w := newProfileWorld(t)
	ctx, cancel := context.WithCancel(t.Context())
	w.onRun = func(ctx context.Context) error {
		if strings.HasSuffix(w.commands(), "recipe.install tmux") {
			cancel()
			return ctx.Err()
		}
		return nil
	}
	req, number := w.assignOrder(profileHead + accessBlocks + directBlocks)
	raw, _ := json.Marshal(req)
	resp, run := w.runner.serve(ctx, strings.NewReader(string(raw)))
	if resp.Error != "" {
		t.Fatal(resp.Error)
	}
	run()
	if got := w.outcome(number); got.State != stateUnclear || got.Profile == nil || got.Profile.Aligned != 1 || got.Profile.Waiting != 3 {
		t.Errorf("%+v, %+v", got, got.Profile)
	}
	if code, _ := w.ask(req); code != control.CodeOrderUsed {
		t.Errorf("a second use: %q", code)
	}
	if n := strings.Count(w.commands(), assignCommand); n != 1 || strings.Contains(w.commands(), "recipe.install mc") {
		t.Errorf("ran %q", w.commands())
	}
}
