package hostservice

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
	"github.com/castrowithcee/qatlas-host/internal/host/hostproposal"
	"github.com/castrowithcee/qatlas-host/internal/host/roothelper"
	"github.com/castrowithcee/qatlas-host/internal/host/securitystore"
	"github.com/castrowithcee/qatlas-host/internal/proposals"
)

// maxNamedAdmins bounds the administrators that the reason of a lock names.
const maxNamedAdmins = 4

// way is an administrator who can log in, with a key that is not new since the login, a password or both.
type way struct {
	name          string
	key, password bool
}

// lockAndKeys proposes to lock the account and to remove each SSH key that is new since the login, unless nobody with
// administrator rights could log in afterwards. A new key counts as no way in, since it may be one of the attacker.
func (r *answerRound) lockAndKeys(ctx context.Context, x securitystore.Suspicion) {
	added, err := r.w.store.NewKeysSince(ctx, x.Time, newKeysRead)
	r.w.warn("store", "the security store cannot be read", err)
	if err != nil {
		return
	}
	keys := r.newKeys(x.ID, added)
	lock := !r.decided(x.ID, hostproposal.LockUserAction, nil)
	if !lock && len(keys) == 0 || !r.readAdmins(ctx) {
		return
	}
	ways := r.waysIn(added)
	if lock {
		r.lock(x, ways)
	}
	for _, k := range keys {
		if len(ways) == 0 && r.isAdmin(k.User) {
			r.gap(x.ID, hostproposal.RemoveKeyAction, control.GapLastAdmin)
			return
		}
		r.add(x, hostproposal.RemoveKey(k.User, k.Fingerprint), "This SSH key of "+k.User+" was found new after that login.")
	}
}

// newKeys are the new keys that are still on the host and not decided yet, together with the decided ones at most
// maxNewKeys.
func (r *answerRound) newKeys(x int64, added []securitystore.NewKey) (keys []securitystore.NewKey) {
	n := 0
	for _, k := range added {
		switch {
		case r.decided(x, hostproposal.RemoveKeyAction, hostproposal.RemoveKey(k.User, k.Fingerprint).Args):
			n++
		case !r.present[k.User+"\t"+k.Fingerprint]:
		case n >= maxNewKeys:
			r.gap(x, hostproposal.RemoveKeyAction, control.GapMoreKeys)
			return keys
		default:
			n++
			keys = append(keys, k)
		}
	}
	return keys
}

// readAdmins reads once a round who can log in as an administrator. Without the answer nothing is proposed that could
// lock the last one out.
func (r *answerRound) readAdmins(ctx context.Context) bool {
	if r.admins == nil && r.adminsErr == nil {
		if r.w.hooks.WaysIn == nil {
			return false
		}
		var res roothelper.Admins
		res, r.adminsErr = r.w.hooks.WaysIn(ctx)
		r.admins = append([]roothelper.Admin{}, res.Admins...)
		r.w.warn("ways-in", "who can log in as an administrator cannot be read through the root helper", r.adminsErr)
	}
	return r.adminsErr == nil
}

func (r *answerRound) isAdmin(user string) bool {
	return slices.ContainsFunc(r.admins, func(a roothelper.Admin) bool { return a.Name == user })
}

// waysIn are the administrators who can log in with a password or with a key that was there before added. A key that no
// look at the keys saw yet is new too.
func (r *answerRound) waysIn(added []securitystore.NewKey) (out []way) {
	for _, a := range r.admins {
		old := func(fp string) bool {
			return r.present[a.Name+"\t"+fp] && !slices.Contains(added, securitystore.NewKey{User: a.Name, Fingerprint: fp})
		}
		if w := (way{a.Name, slices.ContainsFunc(a.Keys, old), a.Password}); w.key || w.password {
			out = append(out, w)
		}
	}
	return out
}

// lock proposes to lock the account and names the administrators who can still log in. For root the action locks the
// password alone and asks for an administrator with a key and a password.
func (r *answerRound) lock(x securitystore.Suspicion, ways []way) {
	root := x.User == "root"
	ways = slices.DeleteFunc(ways, func(w way) bool { return w.name == x.User || root && !(w.key && w.password) })
	if len(ways) == 0 && (root || r.isAdmin(x.User)) {
		r.gap(x.ID, hostproposal.LockUserAction, control.GapLastAdmin)
		return
	}
	why := "This stops every further login of that account."
	if root {
		why = "This stops logins of root with a password; its SSH keys still work."
	}
	var names []string
	for _, w := range ways {
		how := "password"
		if w.key {
			how = "SSH key"
		}
		names = append(names, w.name+" ("+how+")")
	}
	if n := len(names) - maxNamedAdmins; n > 0 {
		names = append(names[:maxNamedAdmins], strconv.Itoa(n)+" more")
	}
	if len(names) > 0 {
		why += " Administrators who can still log in: " + strings.Join(names, ", ") + "."
	}
	r.add(x, hostproposal.LockUser(x.User), why)
}

// propose makes the proposals of the round, the keys last, so that many new keys leave the others room. A proposal that is
// there already, because the service ended before it was noted, is taken as it is.
func (r *answerRound) propose(ctx context.Context) {
	slices.SortStableFunc(r.found, func(a, b candidate) int {
		return btoi(a.measure.Action == hostproposal.RemoveKeyAction) - btoi(b.measure.Action == hostproposal.RemoveKeyAction)
	})
	for _, c := range r.found {
		id := ""
		if i := slices.IndexFunc(r.own, func(o proposals.Owned) bool {
			m := measureOf(o)
			return o.Suspicion == c.suspicion && m.Action == c.measure.Action && slices.Equal(m.Args, c.measure.Args)
		}); i >= 0 {
			id = r.own[i].ID
		} else if id = r.submit(ctx, c); id == "" {
			continue
		}
		r.w.warn("store", "the security store cannot be written", r.w.store.KeepCountermeasure(ctx,
			securitystore.Countermeasure{Suspicion: c.suspicion, Action: c.measure.Action, Args: c.measure.Args, Proposal: id}))
	}
}

// submit stores one proposal of qhost and returns its ID, empty when it has to wait.
func (r *answerRound) submit(ctx context.Context, c candidate) string {
	content, err := json.Marshal(control.ProposalHostChange{Action: c.measure.Action, Args: c.measure.Args})
	if err != nil {
		return ""
	}
	start := time.Now()
	o, err := r.w.proposals.SubmitAs(ctx, proposals.Qhost(c.suspicion),
		control.ProposalSubmitArgs{Kind: control.ProposalKindHostChange, Content: content, Reason: c.reason})
	var refused *control.Error
	switch {
	case err == nil:
		r.w.recordOwn(auditlog.OperationProposalOwnSubmit, start)
		return o.ID
	case errors.As(err, &refused) && refused.Code == control.CodeInvalid:
		r.w.log.Warn("a countermeasure cannot be proposed", "action", c.measure.Action, "error", err)
		r.gap(c.suspicion, c.measure.Action, control.GapNotPossible)
		return securitystore.NotProposable
	case errors.As(err, &refused) && refused.Code == control.CodeProposalLimit:
		r.gap(c.suspicion, c.measure.Action, control.GapLimit)
	}
	return ""
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// countermeasures returns the proposals that qhost made for each suspicion, in the order they are best applied, and what it
// did not propose.
func (w *securityWatch) countermeasures() (map[int64][]control.HostCountermeasure, map[int64][]control.HostCountermeasureGap, error) {
	if w.proposals == nil {
		return nil, nil, nil
	}
	own, err := w.proposals.ListOwn(proposals.Qhost(0))
	if err != nil {
		return nil, nil, err
	}
	slices.Reverse(own) // the oldest first
	slices.SortStableFunc(own, func(a, b proposals.Owned) int {
		return hostproposal.ApplyOrder(measureOf(a).Action) - hostproposal.ApplyOrder(measureOf(b).Action)
	})
	made := map[int64][]control.HostCountermeasure{}
	for _, o := range own {
		m := measureOf(o)
		c := control.HostCountermeasure{ID: o.ID, Action: m.Action, State: o.State, Message: maskText(o.Message)}
		for _, a := range m.Args {
			c.Args = append(c.Args, maskText(a))
		}
		made[o.Suspicion] = append(made[o.Suspicion], c)
	}
	w.gapMu.Lock()
	defer w.gapMu.Unlock()
	return made, w.gaps, nil
}

// readyAnswers returns how many proposals wait for the suspicion and whether no tool is there that can block its address.
func (w *securityWatch) readyAnswers(suspicion int64) (ready int, noTool bool) {
	made, gaps, _ := w.countermeasures()
	for _, c := range made[suspicion] {
		if c.State == control.ProposalOpen {
			ready++
		}
	}
	return ready, slices.ContainsFunc(gaps[suspicion], func(g control.HostCountermeasureGap) bool { return g.Reason == control.GapNoBlockingTool })
}
