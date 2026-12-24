package hostwatch

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
	"github.com/castrowithcee/qatlas-host/internal/stationquery"
)

// Pairings returns every pairing, for a command that contacts the hosts: with the purpose area control off it is refused.
func (w *Watch) Pairings() ([]pairings.Pairing, error) {
	if !w.AreaOn() {
		return nil, errAreaOff()
	}
	list, err := w.list()
	if err != nil {
		w.Log.Warn("the list of pairings cannot be read", "error", err.Error())
		return nil, control.NewError(control.CodeInternal, "the list of pairings cannot be read")
	}
	return list, nil
}

// Coupled returns the pairing of the host called name, as control.HostEntry.Name, when this station may propose there.
// With another role the pairing comes with the error, so the caller can still name it.
func (w *Watch) Coupled(name string) (pairings.Pairing, error) {
	list, err := w.Pairings()
	if err != nil {
		return pairings.Pairing{}, err
	}
	i := slices.IndexFunc(list, func(p pairings.Pairing) bool { return stationquery.Name(p) == name })
	if i < 0 {
		return pairings.Pairing{}, control.NewError(control.CodeNotCoupled, "this host is not coupled to a host of this name")
	}
	if list[i].Role != control.StationRolePropose {
		return list[i], control.NewError(control.CodeCoupledReadOnly, stationquery.Name(list[i])+" gave this host the role read, which may not send proposals")
	}
	return list[i], nil
}

// Propose submits the change of a to the host of p. Like the two below it takes no lock: the files are replaced as a
// whole, and the login tries every key the host may hold.
func (w *Watch) Propose(p pairings.Pairing, a control.ControlProposeArgs) (control.StationProposal, error) {
	change, err := changeOf(a)
	if err != nil {
		return control.StationProposal{}, err
	}
	keys, err := w.keys()
	if err != nil {
		return control.StationProposal{}, err
	}
	res, err := stationquery.Propose(w.ctx, p, keys, change)
	return res, proposalError(p, err, "the proposal")
}

// Withdraw withdraws the proposal id of this station on the host of p.
func (w *Watch) Withdraw(p pairings.Pairing, id string) (control.StationProposal, error) {
	if !stationquery.ValidProposalID(id) {
		return control.StationProposal{}, control.NewError(control.CodeInvalid, "this is not the id of a proposal on a coupled host")
	}
	keys, err := w.keys()
	if err != nil {
		return control.StationProposal{}, err
	}
	res, err := stationquery.Withdraw(w.ctx, p, keys, id)
	return res, proposalError(p, err, "the withdrawal")
}

// Proposals lists the proposals of this station on the host of p.
func (w *Watch) Proposals(p pairings.Pairing) (control.StationProposalsResult, error) {
	keys, err := w.keys()
	if err != nil {
		return control.StationProposalsResult{}, err
	}
	res, err := stationquery.Proposals(w.ctx, p, keys)
	return res, proposalError(p, err, "the question")
}

func (w *Watch) keys() (pairings.Keys, error) {
	keys, err := pairings.LoadKeys(w.Files)
	if err != nil {
		w.Log.Warn("the keys of this instance cannot be read", "error", err.Error())
		return keys, control.NewError(control.CodeInternal, "the keys of this instance cannot be read")
	}
	return keys, nil
}

// The forms of what goes to another host. That host checks the proposal with its own rules, so a name this station
// does not know passes.
var (
	recipeName = regexp.MustCompile(`^[a-z][a-z0-9-]{0,39}$`)
	// The frontends check the values and keep secrets out; the other host checks again.
	settingName = regexp.MustCompile(`^[a-z][a-z0-9-]*=`)
	serviceName = regexp.MustCompile(`^[A-Za-z0-9:_.\\@][A-Za-z0-9:_.\\@-]{0,246}\.service$`)
)

// changeOf translates a into the action of the host administration it stands for. It is the only place that knows the
// actions.
func changeOf(a control.ControlProposeArgs) (control.StationProposeArgs, error) {
	out := control.StationProposeArgs{Reason: a.Reason}
	named := 0
	for _, set := range []bool{a.Updates, a.Refresh, a.Recipe != "", a.RestartService != ""} {
		if set {
			named++
		}
	}
	switch {
	case named != 1 || a.Recipe == "" && (a.Configure || len(a.Settings) > 0) || a.Engine != "" || a.StackAction != "":
		return out, control.NewError(control.CodeInvalid, "a proposal names exactly one change: the updates, a recipe, the restart of a service or an action on a stack")
	case utf8.RuneCountInString(a.Reason) > control.ProposalMaxReasonChars:
		return out, control.NewError(control.CodeInvalid, fmt.Sprintf("the reason may hold at most %d characters", control.ProposalMaxReasonChars))
	case a.Recipe != "" && (!recipeName.MatchString(a.Recipe) || !settingsShaped(a.Settings)):
		return out, control.NewError(control.CodeInvalid, "this is not the name of a recipe, such as restic, with settings as key=value")
	case a.RestartService != "" && !serviceName.MatchString(a.RestartService):
		return out, control.NewError(control.CodeInvalid, "this is not the full name of a service: give it with .service, such as nginx.service")
	default:
		out.Action, out.Args = changeAction(a)
	}
	return out, nil
}

// changeAction is the action and arguments of the one change a names.
func changeAction(a control.ControlProposeArgs) (action string, args []string) {
	switch {
	case a.Updates:
		return "packages.upgrade", nil
	case a.Refresh:
		return "packages.refresh", nil
	case a.Recipe != "":
		return recipeAction(a.Configure), append([]string{a.Recipe}, a.Settings...)
	}
	return "service.restart", []string{a.RestartService}
}

func settingsShaped(settings []string) bool {
	return !slices.ContainsFunc(settings, func(s string) bool { return !settingName.MatchString(s) })
}

func recipeAction(configure bool) string {
	if configure {
		return "recipe.configure"
	}
	return "recipe.install"
}

// proposalError is the answer for err of a question about proposals, nil for nil; what names what was sent.
func proposalError(p pairings.Pairing, err error, what string) error {
	var e *stationquery.ProposalError
	if !errors.As(err, &e) {
		return err
	}
	name := stationquery.Name(p)
	code, text := control.CodeCoupledUnreachable, "no connection to "+name+"; nothing was sent"
	if relay := control.RelayText(string(e.Reason), e.Message, p.Address != ""); relay != "" {
		return control.NewError(string(e.Reason), name+": nothing was sent; "+relay)
	}
	switch e.Reason {
	case stationquery.ReasonHostKey:
		code, text = control.CodeHostKeyMismatch, "the host key of "+name+" is not the one of the pairing; nothing was sent"
	case stationquery.ReasonRejected:
		code, text = control.CodeCoupledRejected, name+" does not accept the key of this host any more; nothing was sent"
		if p.Waiting() {
			code, text = control.CodeCoupledWaiting, name+" has not admitted this control station yet; nothing was sent"
		}
	case stationquery.ReasonTimeout:
		code, text = control.CodeCoupledTimeout, name+" did not answer in time"
	case stationquery.ReasonInvalidAnswer:
		code, text = control.CodeCoupledInvalid, name+" sent no valid answer"
	case stationquery.ReasonUnsupported:
		code, text = control.CodeCoupledUnsupported, "the version of qhost on "+name+" takes no proposals of a control station"
	case stationquery.ReasonRefused:
		code, text = control.CodeCoupledRefused, name+" refused "+what+": "+e.Message+" ("+e.Code+")"
	case stationquery.ReasonUnclear:
		code, text = control.CodeCoupledUnclear, what+" was sent to "+name+", but no valid answer came back, so it may have arrived; the list of the proposals shows it"
	}
	return control.NewError(code, text)
}
