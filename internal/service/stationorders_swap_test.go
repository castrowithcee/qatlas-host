package service_test

import (
	"os"
	"slices"
	"testing"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/stationkeys"
	"github.com/castrowithcee/qatlas-host/internal/stationperms"
)

func (r *orderRig) coupleAs(id string, key ssh.Signer) {
	r.t.Helper()
	r.writeKeys(control.StationRolePropose, stationkeys.Key{ID: id, Type: ssh.KeyAlgoED25519, Key: blobOf(key), Comment: stationkeys.RoleComment(control.StationRolePropose)}.Line())
}

// renew is what a removal or an invitation of the control station does beside its line.
func (r *orderRig) renew(id string) {
	r.t.Helper()
	if err := stationperms.RenewCoupling(r.marks, uint32(os.Getuid()), id); err != nil {
		r.t.Fatal(err)
	}
}

// A host service in other hands can have the key of a station swapped for a moment, at any point of the check.
func TestAKeyThatIsSwappedDuringTheCheckGivesNoOrder(t *testing.T) {
	for name, allow := range map[string]func(r *orderRig){
		"grant": func(r *orderRig) {
			r.grantTo(control.GrantAddArgs{Station: "desk", Action: control.GrantActionContainerRestart, Stack: "demo-stack"})
		},
		"permission of the host": func(r *orderRig) {
			r.permit(stationperms.Permission{Station: "desk", Key: r.key("desk"), Group: stationperms.GroupStacks})
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := startOrders(t, "")
			r.addContainers(map[string]string{"demo-stack-app-1": "demo-stack"})
			allow(r)
			real, thief := r.keys["desk"], newStationKey(t)
			swapIn, swapBack := func() { r.coupleAs("desk", thief) }, func() { r.coupleAs("desk", real) }
			r.asked.Store(&swapBack)
			r.docker.looked.Store(&swapIn)
			swapIn()
			o := r.orderOf("desk", control.StackOrder{Action: control.GrantActionContainerRestart, Stack: "demo-stack", Container: "demo-stack-app-1"})
			r.refused("signed with the other key", second(r.send("desk", r.signed(thief, o))), control.CodeOrderNotPermitted)
			r.nothingRan()
		})
	}
}

func TestAStationThatIsCoupledAgainWithTheSameKeyStartsWithoutGrants(t *testing.T) {
	r := startOrders(t, "")
	add := control.GrantAddArgs{Station: "desk", Action: control.GrantActionStackRestart, Stack: "demo-stack"}
	r.grantTo(add) // coupled by an earlier release, so without a mark
	r.renew("desk")
	r.refused("removed and coupled again, unseen by the service", second(r.order("desk", restartOf("demo-stack"))), control.CodeOrderNotPermitted)
	if list := listGrants(t, r.harness, control.GrantListArgs{}).Grants; len(list) != 0 {
		t.Errorf("the grant is still there: %+v", list)
	}
	r.grantTo(add)
	r.renew("desk")
	if list := listGrants(t, r.harness, control.GrantListArgs{}).Grants; len(list) != 1 || list[0].Invalid != control.GrantNotCoupled {
		t.Errorf("grants %+v", list)
	}
	r.refused("once more", second(r.order("desk", restartOf("demo-stack"))), control.CodeOrderNotPermitted)

	r.grantTo(add)
	marks, err := os.ReadFile(r.marks)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(r.marks, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	r.refused("marks in doubt", second(r.order("desk", restartOf("demo-stack"))), control.CodeOrderNotPermitted)
	r.nothingRan()
	if err := os.WriteFile(r.marks, marks, 0o644); err != nil {
		t.Fatal(err)
	}
	r.done("desk", restartOf("demo-stack"))
}

func TestAnAcceptedOrderThatWaitsBeginsNothingOnceItsRightIsGone(t *testing.T) {
	for name, end := range map[string]func(r *orderRig, id string){
		"removed grant": func(r *orderRig, id string) {
			if err := r.call(control.GrantRemoveCommand, control.GrantRemoveArgs{ID: id}, nil); err != nil {
				r.t.Fatal(err)
			}
		},
		"another key":     func(r *orderRig, _ string) { r.keys["desk"] = newStationKey(r.t); r.couple("desk", "lab") },
		"removed station": func(r *orderRig, _ string) { r.couple("lab") },
		"coupled again":   func(r *orderRig, _ string) { r.renew("desk") },
	} {
		t.Run(name, func(t *testing.T) {
			r := startOrders(t, "")
			g := r.grantTo(control.GrantAddArgs{Station: "desk", Action: control.GrantActionUpdateRun, Stack: "demo-stack"})
			entered, release := r.dep.hold()
			if err := r.call(control.DeployCommand, control.DeployArgs{Stack: "plain-stack"}, nil); err != nil {
				t.Fatal(err)
			}
			<-entered
			res, err := r.order("desk", control.StackOrder{Action: control.GrantActionUpdateRun, Stack: "demo-stack"})
			if err != nil {
				release()
				t.Fatal(err)
			}
			r.active("demo-stack")
			end(r, g.ID)
			release()
			r.idle("demo-stack")
			if pushed := r.git.Pushed(); len(pushed) != 0 {
				t.Fatalf("pushed %v\n%s", pushed, r.logs)
			}
			if name == "removed station" {
				r.couple("desk", "lab")
			}
			if res = r.wait("desk", res.Number); res.State != control.StationOrderFailed || res.Reason != control.OrderReasonRefused {
				t.Errorf("ended as %+v", res)
			}
		})
	}
}

func TestARestartWhoseRightEndsBeforeItBeginsDoesNotRun(t *testing.T) {
	r := startOrders(t, "")
	r.addContainers(map[string]string{"demo-stack-app-1": "demo-stack"})
	r.grantTo(control.GrantAddArgs{Station: "desk", Action: control.GrantActionContainerRestart, Stack: "demo-stack"})
	looks := 0
	end := func() {
		if looks++; looks == 2 { // the first look belongs to the check, the second to the action
			r.renew("desk")
		}
	}
	r.docker.looked.Store(&end)
	res, err := r.order("desk", control.StackOrder{Action: control.GrantActionContainerRestart, Stack: "demo-stack", Container: "demo-stack-app-1"})
	if err != nil {
		t.Fatal(err)
	}
	if res = r.wait("desk", res.Number); res.State != control.StationOrderFailed || res.Reason != control.OrderReasonRefused {
		t.Errorf("ended as %+v", res)
	}
	r.nothingRan()
}

func (r *orderRig) busy(stack string) bool {
	r.t.Helper()
	var st control.StatusResult
	if err := r.call(control.StatusCommand, nil, &st); err != nil {
		r.t.Fatal(err)
	}
	i := slices.IndexFunc(st.Engine.Stacks, func(s control.StackStatus) bool { return s.Name == stack })
	return st.Engine.Stacks[i].ActiveRun != "" || st.Engine.Stacks[i].Busy != ""
}

func (r *orderRig) active(stack string) {
	r.t.Helper()
	r.eventually("the update of "+stack+" in the line", func() bool { return r.busy(stack) })
}

func (r *orderRig) idle(stack string) {
	r.t.Helper()
	r.eventually("the end of the update of "+stack, func() bool { return !r.busy(stack) })
}
