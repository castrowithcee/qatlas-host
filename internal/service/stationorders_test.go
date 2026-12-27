package service_test

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-kit/docker"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/formatnum/formatnumtest"
	"github.com/castrowithcee/qatlas-host/internal/registry/registrytest"
	"github.com/castrowithcee/qatlas-host/internal/service"
	"github.com/castrowithcee/qatlas-host/internal/stationgate"
	"github.com/castrowithcee/qatlas-host/internal/stationkeys"
	"github.com/castrowithcee/qatlas-host/internal/stationorder"
	"github.com/castrowithcee/qatlas-host/internal/stationperms"
	"github.com/castrowithcee/qatlas-host/internal/stationrecords"
	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

const rootlessExample = "rootless:example-owner"

// orderDocker lists the containers a test sets while the service runs.
type orderDocker struct {
	*fakeDocker
	all atomic.Pointer[[]docker.Container]
	// looked, when set, is called before each look at one container.
	looked atomic.Pointer[func()]
}

func (d *orderDocker) Inspect(ctx context.Context, ref string) (docker.Details, error) {
	if f := d.looked.Load(); f != nil {
		(*f)()
	}
	return d.fakeDocker.Inspect(ctx, ref)
}

func (d *orderDocker) List(context.Context) ([]docker.Container, error) {
	if p := d.all.Load(); p != nil {
		return slices.Clone(*p), nil
	}
	return nil, nil
}

// orderRig is a stationRig whose stations desk and lab hold real keys for the role propose.
type orderRig struct {
	*stationRig
	dep    *fakeDeployer
	docker *orderDocker
	engine string
	host   string
	perms  string
	marks  string
	keys   map[string]ssh.Signer
	// asked, when set, is called when the host keys are read, in the middle of the check of an order.
	asked atomic.Pointer[func()]
}

func newStationKey(t *testing.T) ssh.Signer {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	key, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func startOrders(t *testing.T, engine string, opts ...func(*service.Config)) *orderRig {
	t.Helper()
	etc, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r := &orderRig{dep: &fakeDeployer{}, docker: &orderDocker{fakeDocker: &fakeDocker{details: map[string]docker.Details{}}}, engine: engine,
		host: ssh.FingerprintSHA256(newStationKey(t).PublicKey()), perms: filepath.Join(etc, "station-permissions.json"), marks: filepath.Join(etc, "station-couplings.json"),
		keys: map[string]ssh.Signer{"desk": newStationKey(t), "lab": newStationKey(t)}}
	if engine == "" {
		r.engine = control.EngineSystem
	}
	srv := registrytest.New(t, registrytest.Config{Repos: map[string][]string{"demo/app": {"0.9.1", "0.9.2", "1.2.3", "1.3.0"}}})
	r.stationRig = startStations(t, engine, append([]func(*service.Config){withRegistry(srv.URL), func(c *service.Config) {
		c.Docker, c.Deployer = r.docker, r.dep
		service.StationGate(c, func(g *stationgate.Gate) {
			g.Permissions, g.Couplings = r.perms, r.marks
			g.HostKeys = func(context.Context) ([]string, error) {
				if f := r.asked.Load(); f != nil {
					(*f)()
				}
				return []string{"SHA256:other", r.host}, nil
			}
		})
	}}, opts...)...)
	for role, home := range r.homes {
		if r.homes[role], err = filepath.EvalSymlinks(home); err != nil {
			t.Fatal(err)
		}
	}
	r.couple("desk", "lab")
	// The folders of the real files are writable by their owner only, whatever the umask of the test is.
	home := r.homes[control.StationRolePropose]
	for _, dir := range []string{home, filepath.Join(home, ".ssh"), etc} {
		if err := os.Chmod(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return r
}

func blobOf(key ssh.Signer) string {
	return strings.Fields(string(ssh.MarshalAuthorizedKey(key.PublicKey())))[1]
}

func (r *orderRig) couple(ids ...string) {
	r.t.Helper()
	var lines []string
	for _, id := range ids {
		lines = append(lines, stationkeys.Key{ID: id, Type: ssh.KeyAlgoED25519, Key: blobOf(r.keys[id]), Comment: stationkeys.RoleComment(control.StationRolePropose)}.Line())
	}
	r.writeKeys(control.StationRolePropose, lines...)
}

func (r *orderRig) key(id string) string { return ssh.FingerprintSHA256(r.keys[id].PublicKey()) }

func (r *orderRig) grantTo(a control.GrantAddArgs) control.Grant {
	r.t.Helper()
	a.Confirm = true
	if a.Key == "" {
		a.Key = r.key(a.Station)
	}
	var res control.GrantAddResult
	if err := r.call(control.GrantAddCommand, a, &res); err != nil {
		r.t.Fatal(err)
	}
	return res.Grant
}

func (r *orderRig) permit(list ...stationperms.Permission) {
	r.t.Helper()
	if err := stationperms.Change(r.perms, uint32(os.Getuid()), func([]stationperms.Permission) []stationperms.Permission { return list }); err != nil {
		r.t.Fatal(err)
	}
}

func (r *orderRig) signed(key ssh.Signer, o stationorder.Order) []byte {
	r.t.Helper()
	data, err := stationorder.Sign(key, o)
	if err != nil {
		r.t.Fatal(err)
	}
	return data
}

func (r *orderRig) orderOf(id string, o control.StackOrder) stationorder.Order {
	if o.Engine == "" {
		o.Engine = r.engine
	}
	return stationorder.New(r.host, id, o.Action, o.Args(), time.Now())
}

// send hands data to the service as the station id and returns the answer of the acceptance.
func (r *orderRig) send(id string, data []byte) (control.StationOrderResult, error) {
	raw, err := r.ask(exampleStationPropose, control.StationRolePropose, id, control.StationStackOrderCommand, control.StationStackOrderArgs{Engine: r.engine, Order: data})
	var res control.StationOrderResult
	if err == nil {
		err = json.Unmarshal(raw, &res)
	}
	return res, err
}

func (r *orderRig) order(id string, o control.StackOrder) (control.StationOrderResult, error) {
	r.t.Helper()
	return r.send(id, r.signed(r.keys[id], r.orderOf(id, o)))
}

// wait returns the order of id once it has ended.
func (r *orderRig) wait(id, number string) control.StationOrderResult {
	r.t.Helper()
	for deadline := testwait.Deadline(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		raw, err := r.ask(exampleStationPropose, control.StationRolePropose, id, control.StationStackOrderStatusCommand, control.StationStackOrderStatusArgs{Engine: r.engine, Number: number})
		if err != nil {
			r.t.Fatal(err)
		}
		var res control.StationOrderResult
		if err := json.Unmarshal(raw, &res); err != nil {
			r.t.Fatal(err)
		}
		if res.State != control.StationOrderRunning {
			return res
		}
		if time.Now().After(deadline) {
			r.t.Fatal("the order did not end")
		}
	}
}

func (r *orderRig) done(id string, o control.StackOrder) {
	r.t.Helper()
	res, err := r.order(id, o)
	if err != nil {
		r.t.Fatalf("%+v: %v", o, err)
	}
	if res = r.wait(id, res.Number); res.State != control.StationOrderDone {
		r.t.Fatalf("%+v ended as %+v\n%s", o, res, r.logs)
	}
}

func (r *orderRig) refused(name string, err error, code string) {
	r.t.Helper()
	if !hasCode(err, code) {
		r.t.Errorf("%s: %v, want %s", name, err, code)
	}
}

// ran is everything the orders of a test could have done.
func (r *orderRig) ran() []string {
	r.dep.mu.Lock()
	defer r.dep.mu.Unlock()
	return append(slices.Clone(r.dep.calls), r.docker.calls()...)
}

func (r *orderRig) nothingRan() {
	r.t.Helper()
	if got := r.ran(); len(got) != 0 {
		r.t.Fatalf("a refused order ran %v", got)
	}
	if pushed := r.git.Pushed(); len(pushed) != 0 {
		r.t.Fatalf("a refused order pushed %v", pushed)
	}
}

func (r *orderRig) allowed(id string) control.StationStackAllowedResult {
	r.t.Helper()
	raw, err := r.ask(exampleStationPropose, control.StationRolePropose, id, control.StationStackAllowedCommand, nil)
	if err != nil {
		r.t.Fatal(err)
	}
	var res control.StationStackAllowedResult
	if err := json.Unmarshal(raw, &res); err != nil {
		r.t.Fatal(err)
	}
	return res
}

func restartOf(stack string) control.StackOrder {
	return control.StackOrder{Action: control.GrantActionStackRestart, Stack: stack}
}

func (r *orderRig) addContainers(names map[string]string) {
	var all []docker.Container
	for name, stack := range names {
		ct := running("id-"+name, name, map[string]string{lblProject: stack, lblDir: filepath.Join(r.dir, stack)})
		r.docker.details[name], r.docker.details[ct.ID] = docker.Details{Container: ct}, docker.Details{Container: ct}
		all = append(all, ct)
	}
	r.docker.all.Store(&all)
}

func TestAGrantOfAControlStationRunsItsActionOnItsStackOnly(t *testing.T) {
	r := startOrders(t, "")
	r.addContainers(map[string]string{"demo-stack-app-1": "demo-stack", "plain-stack-app-1": "plain-stack"})
	r.refused("without a grant", second(r.order("desk", restartOf("demo-stack"))), control.CodeOrderNotPermitted)
	for _, action := range control.GrantActions {
		r.grantTo(control.GrantAddArgs{Station: "desk", Action: action, Stack: "demo-stack"})
	}
	container := control.StackOrder{Action: control.GrantActionContainerRestart, Stack: "demo-stack", Container: "plain-stack-app-1"}
	r.refused("a container of another stack", second(r.order("desk", container)), control.CodeOrderNotPermitted)
	// The engine takes an ID and the start of one too, but each spelling would pass as another order.
	container.Container = "id-demo-stack-app-1"
	r.refused("the ID of a container", second(r.order("desk", container)), control.CodeOrderNotPermitted)
	container.Container = "no-such-container"
	r.refused("no container", second(r.order("desk", container)), control.CodeOrderNotPermitted)
	r.refused("another stack", second(r.order("desk", restartOf("plain-stack"))), control.CodeOrderNotPermitted)
	r.refused("a stack that is none", second(r.order("desk", restartOf("later-stack"))), control.CodeOrderNotPermitted)
	r.refused("another station", second(r.order("lab", restartOf("demo-stack"))), control.CodeOrderNotPermitted)
	r.nothingRan()

	container.Container = "demo-stack-app-1"
	for _, o := range []control.StackOrder{restartOf("demo-stack"), container, {Action: control.GrantActionUpdateCheck, Stack: "demo-stack"}, {Action: control.GrantActionUpdateRun, Stack: "demo-stack"}} {
		r.done("desk", o)
	}
	if got := r.ran(); !slices.Contains(got, "restart demo-stack") || !slices.Contains(got, "restart/10s id-demo-stack-app-1") {
		t.Errorf("ran %v", got)
	}
	if pushed := r.git.Pushed(); len(pushed) != 1 {
		t.Errorf("pushed %v", pushed)
	}
	r.refused("the same again at once", second(r.order("desk", restartOf("demo-stack"))), control.CodeOrderBusy)

	raw, err := r.ask(exampleStationPropose, control.StationRolePropose, "desk", control.StationStackOrdersCommand, nil)
	var list control.StationStackOrdersResult
	if err != nil || json.Unmarshal(raw, &list) != nil || len(list.Orders) != 4 || strings.Contains(string(raw), r.dir) {
		t.Fatalf("orders %s, %v", raw, err)
	}
	raw, err = r.ask(exampleStationPropose, control.StationRolePropose, "lab", control.StationStackOrdersCommand, nil)
	if err != nil || json.Unmarshal(raw, &list) != nil || len(list.Orders) != 0 {
		t.Fatalf("another station sees %s, %v", raw, err)
	}
}

// eventually waits until ok answers true.
func (r *orderRig) eventually(what string, ok func() bool) {
	r.t.Helper()
	for deadline := testwait.Deadline(5 * time.Second); !ok(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			r.t.Fatalf("no %s", what)
		}
	}
}

func second(_ control.StationOrderResult, err error) error { return err }

func TestAnOrderThatIsNotWhatTheStationSignedForThisHostRunsNothing(t *testing.T) {
	r := startOrders(t, "")
	r.grantTo(control.GrantAddArgs{Station: "desk", Action: control.GrantActionStackRestart, Stack: "demo-stack"})
	r.grantTo(control.GrantAddArgs{Station: "lab", Action: control.GrantActionStackRestart, Stack: "demo-stack"})
	good := r.orderOf("desk", restartOf("demo-stack"))
	data := r.signed(r.keys["desk"], good)

	r.refused("another station in the request", second(r.send("lab", data)), control.CodeOrderInvalid)
	r.refused("the key of another station", second(r.send("desk", r.signed(r.keys["lab"], good))), control.CodeOrderInvalid)
	changed := []byte(strings.Replace(string(data), `"order":"ey`, `"order":"eY`, 1))
	r.refused("changed", second(r.send("desk", changed)), control.CodeOrderInvalid)
	r.refused("no order", second(r.send("desk", []byte("{}"))), control.CodeOrderInvalid)

	other := good
	other.Host = ssh.FingerprintSHA256(newStationKey(t).PublicKey())
	r.refused("another host", second(r.send("desk", r.signed(r.keys["desk"], other))), control.CodeOrderInvalid)
	late := good
	late.Expires = time.Now().Add(-time.Second).Unix()
	r.refused("ended", second(r.send("desk", r.signed(r.keys["desk"], late))), control.CodeOrderExpired)
	elsewhere := restartOf("demo-stack")
	elsewhere.Engine = rootlessExample
	r.refused("another engine", second(r.order("desk", elsewhere)), control.CodeOrderInvalid)
	more := good
	more.Args = append(slices.Clone(more.Args), "--force")
	r.refused("an argument more", second(r.send("desk", r.signed(r.keys["desk"], more))), control.CodeOrderInvalid)
	stop := good
	stop.Action = "stack.stop"
	r.refused("another action", second(r.send("desk", r.signed(r.keys["desk"], stop))), control.CodeOrderInvalid)
	_, err := r.ask(exampleStationPropose, control.StationRolePropose, "desk", control.StationStackOrderCommand,
		map[string]any{"engine": r.engine, "order": data, "force": true})
	r.refused("an unknown argument", err, control.CodeBadRequest)
	r.nothingRan()

	res, err := r.send("desk", data)
	if err != nil {
		t.Fatal(err)
	}
	r.wait("desk", res.Number)
	r.refused("again", second(r.send("desk", data)), control.CodeOrderUsed)
	if got := r.ran(); len(got) != 1 {
		t.Fatalf("ran %v", got)
	}
}

func TestAControlStationThatOnlyReadsGivesNoOrder(t *testing.T) {
	r := startOrders(t, "")
	r.writeKeys(control.StationRoleRead, stationkeys.Key{ID: "watch", Type: ssh.KeyAlgoED25519, Key: blobOf(r.keys["desk"])}.Line())
	r.refused("a grant", r.call(control.GrantAddCommand, control.GrantAddArgs{Station: "watch", Key: r.key("desk"), Action: control.GrantActionStackRestart, Stack: "demo-stack", Confirm: true}, nil), control.CodeNoSuchStation)
	data := r.signed(r.keys["desk"], r.orderOf("watch", restartOf("demo-stack")))
	for command, args := range map[string]any{control.StationStackOrderCommand: control.StationStackOrderArgs{Engine: r.engine, Order: data},
		control.StationStackOrdersCommand: nil, control.StationStackAllowedCommand: nil} {
		_, err := r.ask(exampleStation, control.StationRoleRead, "watch", command, args)
		r.refused(command, err, control.CodeNotAllowed)
	}
	r.refused("on the other channel", second(r.send("watch", data)), control.CodeNotAllowed)
	r.nothingRan()
}

func TestAGrantThatEndedAcceptsNoOrderOnAnOpenConnection(t *testing.T) {
	r := startOrders(t, "")
	g := r.grantTo(control.GrantAddArgs{Station: "desk", Action: control.GrantActionStackRestart, Stack: "demo-stack"})
	r.peers.as(exampleStationPropose)
	ctx := client.WithStation(context.Background(), "desk")
	c, err := client.Dial(ctx, r.channels[control.StationRolePropose])
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := c.Call(ctx, control.StationStacksCommand, nil, nil); err != nil {
		t.Fatal(err)
	}
	r.peers.as(0)
	send := func() error {
		data := r.signed(r.keys["desk"], r.orderOf("desk", restartOf("demo-stack")))
		return c.Call(ctx, control.StationStackOrderCommand, control.StationStackOrderArgs{Engine: r.engine, Order: data}, nil)
	}
	if err := r.call(control.GrantRemoveCommand, control.GrantRemoveArgs{ID: g.ID}, nil); err != nil {
		t.Fatal(err)
	}
	r.refused("removed", send(), control.CodeOrderNotPermitted)

	row := `{"schema":2,"grants":[{"id":"g-00000001","user":"","uid":0,"action":"stack.restart","stack":"demo-stack","station":"desk","key":"%s"%s,"created_at":"2030-01-01T00:00:00Z","created_by":0}]}`
	formatnumtest.Seed(t, grantsFile(r.harness), fmt.Sprintf(row, r.key("desk"), `,"expires":"2020-01-01"`))
	r.refused("expired", send(), control.CodeOrderNotPermitted)
	formatnumtest.Seed(t, grantsFile(r.harness), `{"schema":2,"grants":[`)
	r.refused("damaged", send(), control.CodeOrderNotPermitted)

	formatnumtest.Seed(t, grantsFile(r.harness), fmt.Sprintf(row, r.key("desk"), ""))
	r.keys["desk"] = newStationKey(t)
	r.couple("desk", "lab")
	r.refused("another key under the same id", send(), control.CodeOrderNotPermitted)
	r.couple("lab")
	r.refused("removed station", send(), control.CodeNotAllowed)
	r.nothingRan()
}

func TestTheHostGroupReachesEveryStackOfTheSystemEngine(t *testing.T) {
	r := startOrders(t, "")
	r.permit(stationperms.Permission{Station: "desk", Key: r.key("desk"), Group: stationperms.GroupServices})
	r.refused("another group", second(r.order("desk", restartOf("plain-stack"))), control.CodeOrderNotPermitted)
	r.permit(stationperms.Permission{Station: "desk", Key: r.key("desk"), Group: stationperms.GroupStacks, Expires: "2020-01-01"})
	r.refused("expired", second(r.order("desk", restartOf("plain-stack"))), control.CodeOrderNotPermitted)
	r.permit(stationperms.Permission{Station: "desk", Key: r.key("lab"), Group: stationperms.GroupStacks})
	r.refused("for another key", second(r.order("desk", restartOf("plain-stack"))), control.CodeOrderNotPermitted)
	r.nothingRan()

	r.permit(stationperms.Permission{Station: "desk", Key: r.key("desk"), Group: stationperms.GroupStacks})
	if got := r.allowed("desk"); len(got.Stacks) == 0 || !slices.Equal(got.Stacks[0].Actions, control.GrantActions) || got.Stacks[0].Engine != control.EngineSystem {
		t.Errorf("allowed %+v", got)
	}
	if got := r.allowed("lab"); len(got.Stacks) != 0 {
		t.Errorf("allowed for another station %+v", got)
	}
	r.done("desk", restartOf("plain-stack"))
	r.refused("another station", second(r.order("lab", restartOf("demo-stack"))), control.CodeOrderNotPermitted)

	// A stack that came later belongs to the group from its first moment.
	r.refused("not there yet", second(r.order("desk", restartOf("later-stack"))), control.CodeOrderNotPermitted)
	later := filepath.Join(r.dir, "later-stack")
	if err := os.CopyFS(later, os.DirFS(filepath.Join(r.dir, "plain-stack"))); err != nil {
		t.Fatal(err)
	}
	if err := r.call(control.DeployCommand, control.DeployArgs{Stack: "later-stack"}, nil); err != nil {
		t.Fatal(err)
	}
	// The run is recorded before it gives up the slot of the stack, and a restart needs the slot.
	r.waitStatus("the deploy ends", func(st control.StatusResult) bool {
		later := stacksNamed(st, "later-stack")
		return len(later) == 1 && later[0].LastRun == "succeeded" && later[0].ActiveRun == "" && later[0].Busy == ""
	})
	r.done("desk", restartOf("later-stack"))
	r.permit()
	r.refused("taken back", second(r.order("desk", restartOf("demo-stack"))), control.CodeOrderNotPermitted)
	if err := os.WriteFile(r.perms, []byte(`{"schema":1,`), 0o600); err != nil {
		t.Fatal(err)
	}
	r.refused("damaged", second(r.order("desk", restartOf("demo-stack"))), control.CodeOrderNotPermitted)
}

func TestTheHostGroupOfAnInvitationCountsForTheKeyItVouchedFor(t *testing.T) {
	r := startOrders(t, "")
	single := newStationKey(t)
	r.permit(stationperms.Permission{Station: "desk", Group: stationperms.GroupStacks, Invitation: blobOf(single), Host: r.host})
	r.refused("without a voucher", second(r.order("desk", restartOf("demo-stack"))), control.CodeOrderNotPermitted)
	redeem := func(vouched ssh.Signer) {
		t.Helper()
		v, err := stationorder.Vouch(single, r.host, "desk", blobOf(vouched))
		if err != nil {
			t.Fatal(err)
		}
		r.writeKeys(control.StationRolePropose, stationkeys.Key{ID: "desk", Type: ssh.KeyAlgoED25519, Key: blobOf(r.keys["desk"]),
			Comment: stationkeys.RoleComment(control.StationRolePropose) + " voucher=" + v}.Line())
	}
	redeem(r.keys["lab"])
	r.refused("a voucher for another key", second(r.order("desk", restartOf("demo-stack"))), control.CodeOrderNotPermitted)
	r.nothingRan()
	redeem(r.keys["desk"])
	r.done("desk", restartOf("demo-stack"))
}

func TestARootlessInstanceObeysItsOwnGrantsOnly(t *testing.T) {
	r := startOrders(t, rootlessExample)
	on := true
	if err := r.call(control.StationAccessSetCommand, control.StationAccessArgs{On: &on}, nil); err != nil {
		t.Fatal(err)
	}
	r.permit(stationperms.Permission{Station: "desk", Key: r.key("desk"), Group: stationperms.GroupStacks})
	r.refused("the group of the host", second(r.order("desk", restartOf("demo-stack"))), control.CodeOrderNotPermitted)
	if got := r.allowed("desk"); len(got.Stacks) != 0 {
		t.Errorf("allowed %+v", got)
	}
	r.nothingRan()

	g := r.grantTo(control.GrantAddArgs{Station: "desk", AllStacks: true})
	if got := r.allowed("desk"); len(got.Stacks) == 0 || got.Stacks[0].Engine != rootlessExample {
		t.Errorf("allowed %+v", got)
	}
	r.done("desk", restartOf("plain-stack"))
	r.refused("another station", second(r.order("lab", restartOf("demo-stack"))), control.CodeOrderNotPermitted)
	off := false
	if err := r.call(control.StationAccessSetCommand, control.StationAccessArgs{On: &off}, nil); err != nil {
		t.Fatal(err)
	}
	r.refused("switched off", second(r.order("desk", restartOf("demo-stack"))), control.CodeStationsOff)
	if err := r.call(control.StationAccessSetCommand, control.StationAccessArgs{On: &on}, nil); err != nil {
		t.Fatal(err)
	}
	if err := r.call(control.GrantRemoveCommand, control.GrantRemoveArgs{ID: g.ID}, nil); err != nil {
		t.Fatal(err)
	}
	r.refused("removed", second(r.order("desk", restartOf("demo-stack"))), control.CodeOrderNotPermitted)
	if got := r.ran(); len(got) != 1 {
		t.Errorf("ran %v", got)
	}
}

func TestAGrantForAControlStationNeedsItsKeyAndTheRightForm(t *testing.T) {
	r := startOrders(t, "")
	add := func(a control.GrantAddArgs) error { return r.call(control.GrantAddCommand, a, nil) }
	base := control.GrantAddArgs{Station: "desk", Key: r.key("desk"), Action: control.GrantActionStackRestart, Stack: "demo-stack", Confirm: true}
	with := func(edit func(*control.GrantAddArgs)) control.GrantAddArgs { a := base; edit(&a); return a }
	err := add(with(func(a *control.GrantAddArgs) { a.Key = r.key("lab") }))
	r.refused("the key of another station", err, control.CodeStationKey)
	if strings.Contains(err.Error(), r.key("desk")) {
		t.Errorf("the refusal names the key: %v", err)
	}
	for name, tc := range map[string]struct {
		args control.GrantAddArgs
		code string
	}{
		"no key":          {with(func(a *control.GrantAddArgs) { a.Key = "" }), control.CodeInvalid},
		"no station":      {with(func(a *control.GrantAddArgs) { a.Station = "" }), control.CodeInvalid},
		"a user too":      {with(func(a *control.GrantAddArgs) { a.User = "example-admin" }), control.CodeInvalid},
		"unknown station": {with(func(a *control.GrantAddArgs) { a.Station = "attic" }), control.CodeNoSuchStation},
		"another action":  {with(func(a *control.GrantAddArgs) { a.Action = "stack.stop" }), control.CodeGrantAction},
		"unknown stack":   {with(func(a *control.GrantAddArgs) { a.Stack = "later-stack" }), control.CodeNoSuchStack},
		"past day":        {with(func(a *control.GrantAddArgs) { a.Expires = "2020-01-01" }), control.CodeInvalid},
		"all and one":     {with(func(a *control.GrantAddArgs) { a.AllStacks = true }), control.CodeInvalid},
		"all of system":   {control.GrantAddArgs{Station: "desk", Key: r.key("desk"), AllStacks: true, Confirm: true}, control.CodeInvalid},
	} {
		r.refused(name, add(tc.args), tc.code)
	}
	if list := listGrants(t, r.harness, control.GrantListArgs{}).Grants; len(list) != 0 {
		t.Fatalf("grants %+v", list)
	}
	g := r.grantTo(base)
	if list := listGrants(t, r.harness, control.GrantListArgs{Station: "desk"}).Grants; len(list) != 1 || list[0].ID != g.ID || list[0].Invalid != "" {
		t.Fatalf("grants %+v", list)
	}
	if list := listGrants(t, r.harness, control.GrantListArgs{Station: "lab"}).Grants; len(list) != 0 {
		t.Fatalf("grants %+v", list)
	}
	r.peers.as(exampleAdmin)
	r.refused("proposed removal", r.call(control.ProposalSubmitCommand, control.ProposalSubmitArgs{Kind: control.ProposalKindGrantRemove, Content: json.RawMessage(`{"id":"` + g.ID + `"}`), Reason: "example"}, nil), control.CodeInvalid)
	r.peers.as(0)

	// A grant of the station is none of a user, root's own ID included.
	formatnumtest.Seed(t, grantsFile(r.harness), fmt.Sprintf(`{"schema":1,"grants":[%s]}`, fmt.Sprintf(grantRow, "g-00000001", "example-admin", exampleAdmin, control.GrantActionStackRestart, "demo-stack", "")))
	r.refused("the grant of a user", second(r.order("desk", restartOf("demo-stack"))), control.CodeOrderNotPermitted)
	r.nothingRan()
}

func TestTheGrantsOfARemovedControlStationEnd(t *testing.T) {
	r := startOrders(t, "")
	r.grantTo(control.GrantAddArgs{Station: "desk", Action: control.GrantActionStackRestart, Stack: "demo-stack"})
	r.grantTo(control.GrantAddArgs{Station: "lab", Action: control.GrantActionStackRestart, Stack: "demo-stack"})
	r.couple("lab")
	if err := r.stacks(exampleStationPropose, control.StationRolePropose, "lab"); err != nil {
		t.Fatal(err)
	}
	if list := listGrants(t, r.harness, control.GrantListArgs{}).Grants; len(list) != 1 || list[0].Station != "lab" {
		t.Fatalf("grants %+v", list)
	}
	r.couple("desk", "lab")
	r.refused("coupled again with the same key", second(r.order("desk", restartOf("demo-stack"))), control.CodeOrderNotPermitted)
	r.nothingRan()
}

func TestTheActionLogNamesStationActionAndStackOfEveryOrder(t *testing.T) {
	r := startOrders(t, "")
	g := r.grantTo(control.GrantAddArgs{Station: "desk", Action: control.GrantActionStackRestart, Stack: "demo-stack"})
	r.refused("another stack", second(r.order("desk", restartOf("plain-stack"))), control.CodeOrderNotPermitted)
	r.done("desk", restartOf("demo-stack"))
	var log control.DeployLogListResult
	if err := r.call(control.HostLogListCommand, control.HostLogListArgs{}, &log); err != nil {
		t.Fatal(err)
	}
	has := func(command, stack, code, grant string) bool {
		return slices.ContainsFunc(log.Entries, func(e control.DeployLogEntry) bool {
			return e.Command == command && e.Station == "desk" && e.Action == control.GrantActionStackRestart && e.Stack == stack && e.ErrorCode == code && e.Grant == grant
		})
	}
	if !has(control.StationStackOrderCommand, "plain-stack", control.CodeOrderNotPermitted, "") || !has(control.StationStackOrderCommand, "demo-stack", "", "") ||
		!has(control.StackRestartCommand, "demo-stack", "", g.ID) {
		t.Errorf("entries %+v", log.Entries)
	}
}

func TestAnOrderThatBrokeOffWithTheServiceIsUnclearAndNeverRunsAgain(t *testing.T) {
	var data []byte
	var number string
	host, desk := ssh.FingerprintSHA256(newStationKey(t).PublicKey()), newStationKey(t)
	r := startOrders(t, "", func(c *service.Config) {
		o := stationorder.New(host, "desk", control.GrantActionStackRestart, []string{control.EngineSystem, "demo-stack"}, time.Now())
		number = o.Number
		var err error
		if data, err = stationorder.Sign(desk, o); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(c.StateDir, 0o700); err != nil {
			t.Fatal(err)
		}
		claimed, err := stationrecords.Records{Dir: filepath.Join(c.StateDir, "station-orders"), Owner: uint32(os.Getuid()), Now: time.Now}.Claim(o, o.Args, time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		claimed.Release()
	})
	r.keys["desk"], r.host = desk, host
	r.couple("desk", "lab")
	r.permit(stationperms.Permission{Station: "desk", Key: r.key("desk"), Group: stationperms.GroupStacks})
	if res := r.wait("desk", number); res.State != control.StationOrderUnclear {
		t.Errorf("state %+v", res)
	}
	r.refused("again", second(r.send("desk", data)), control.CodeOrderUsed)
	r.nothingRan()
	var log control.DeployLogListResult
	if err := r.call(control.HostLogListCommand, control.HostLogListArgs{}, &log); err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(log.Entries, func(e control.DeployLogEntry) bool {
		return e.Command == control.StackRestartCommand && e.Station == "desk" && e.ErrorCode == control.CodeOrderUnclear
	}) {
		t.Errorf("entries %+v", log.Entries)
	}
}

func TestAnOrderAnswersBeforeItsActionEndsAndAFailureIsNamed(t *testing.T) {
	r := startOrders(t, "")
	r.addContainers(map[string]string{"demo-stack-app-1": "demo-stack"})
	r.grantTo(control.GrantAddArgs{Station: "desk", Action: control.GrantActionContainerRestart, Stack: "demo-stack"})
	if got := r.allowed("desk"); len(got.Stacks) != 1 || !slices.Equal(got.Stacks[0].Containers, []string{"demo-stack-app-1"}) {
		t.Errorf("allowed %+v", got)
	}
	hold := make(chan struct{})
	r.docker.mu.Lock()
	r.docker.waitFn = func(context.Context) ([]docker.WaitResult, error) {
		<-hold
		return nil, errors.New("example failure below /example/path")
	}
	r.docker.mu.Unlock()
	res, err := r.order("desk", control.StackOrder{Action: control.GrantActionContainerRestart, Stack: "demo-stack", Container: "demo-stack-app-1"})
	if err != nil || res.State != control.StationOrderRunning {
		t.Fatalf("%+v, %v", res, err)
	}
	close(hold)
	if res = r.wait("desk", res.Number); res.State != control.StationOrderFailed {
		t.Errorf("ended as %+v", res)
	}
}
