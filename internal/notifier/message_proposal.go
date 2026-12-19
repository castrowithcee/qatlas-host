package notifier

import (
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
)

// EventProposalSubmitted is a new proposal an agent or a control station stored, in the host service or a deploy
// service. It is never urgent: several of them in the collection time make one message with their number. A channel
// receives it only when it selected it, see OptInEvents. The message names the kind, the sender, the stack or area
// and the expiry, never the reason or the content of the proposal.
const EventProposalSubmitted = "proposal-submitted"

// OptInEvents are the events a channel receives only when it selects them: an empty selection, the default of a new
// channel and the update of a stored one never add them.
var OptInEvents = []string{EventProposalSubmitted}

// The areas a proposal is stored in: the host service or a deploy service.
const (
	AreaHost   = "host"
	AreaDeploy = "deploy"
)

// ProposalInfo describes the proposal of EventProposalSubmitted. Its texts are the forms checked by cleanProposal
// and nothing else: the sender is a name of the host or the id of a control station, never text of the agent.
type ProposalInfo struct {
	Kind string `json:"kind"`
	// Sender is the user name of the submitter; ControlStation is the id of the control station when one submitted
	// over that account.
	Sender         string `json:"sender"`
	ControlStation string `json:"control_station,omitempty"`
	// Area is AreaHost or AreaDeploy; the stack, if the proposal names one, is the Stack of the event.
	Area    string `json:"area"`
	Expires string `json:"expires"`
}

// NewProposalEvent is the event of a stored proposal. stack is empty when the proposal names none.
func NewProposalEvent(area, kind, sender, station, stack string, expires time.Time) Event {
	return cleanProposal(Event{Type: EventProposalSubmitted, Stack: stack, Time: expires,
		Proposal: &ProposalInfo{Kind: kind, Sender: sender, ControlStation: station, Area: area, Expires: utc(expires)}})
}

var (
	proposalKindRe   = regexp.MustCompile(`^[a-z][a-z0-9-]{0,39}$`)
	proposalSenderRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]{0,31}\$?$`)
	proposalStackRe  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
)

// cleanProposal limits the texts of a proposal event to their checked forms: they come from the service of the
// proposal, which may be a deploy instance. What does not fit is replaced by a fixed word or dropped.
func cleanProposal(ev Event) Event {
	p := ProposalInfo{Kind: "unknown", Sender: "unknown", Area: AreaHost}
	if ev.Proposal != nil {
		p = *ev.Proposal
	}
	if !proposalKindRe.MatchString(p.Kind) {
		p.Kind = "unknown"
	}
	if !proposalSenderRe.MatchString(p.Sender) {
		p.Sender = "unknown"
	}
	if p.ControlStation != "" && !auditlog.ValidStation(p.ControlStation) {
		p.ControlStation = ""
	}
	if p.Area != AreaDeploy {
		p.Area = AreaHost
	}
	if t, err := time.Parse(time.RFC3339, p.Expires); err != nil {
		p.Expires = ""
	} else {
		p.Expires = utc(t)
	}
	if !proposalStackRe.MatchString(ev.Stack) {
		ev.Stack = ""
	}
	ev.Proposal = &p
	return ev
}

// proposalFrom is who sent the proposal, for a message.
func proposalFrom(p *ProposalInfo) string {
	if p.ControlStation != "" {
		return "control station " + p.ControlStation
	}
	return "user " + p.Sender
}

// proposalWhere is the stack or area a proposal is for, for a message. stack is the name of the stack as the text
// shows it.
func proposalWhere(ev Event, stack string) string {
	switch {
	case stack != "":
		return "stack " + stack
	case ev.Proposal != nil && ev.Proposal.Area == AreaDeploy && ev.Instance != "":
		return "the deploy service (rootless engine of " + ev.Instance + ")"
	case ev.Proposal != nil && ev.Proposal.Area == AreaDeploy:
		return "the deploy service"
	}
	return "the host"
}

// proposalSubject is the subject of a proposal-submitted event in a digest: its stack or its area.
func proposalSubject(ev Event) Subject {
	ev = cleanProposal(ev)
	if ev.Stack != "" {
		return Subject{Area: "stack", Name: originStack(ev)}
	}
	return Subject{Area: "area", Name: strings.TrimPrefix(proposalWhere(ev, ""), "the ")}
}

// proposalDecide names where an operator decides on proposals.
const proposalDecide = "Decide in Overview > Proposals."

// proposalMessage writes the notification of a proposal-submitted event.
// ev is cleaned, see Message, and its Stack is the name as the text shows it.
func proposalMessage(ev Event) (string, []string) {
	p := ev.Proposal
	where := proposalWhere(ev, ev.Stack)
	subject := "New proposal for " + where
	text := []string{"1 new proposal: " + p.Kind + " from " + proposalFrom(p) + " for " + where + "."}
	if p.Expires != "" {
		text = append(text, "Expires: "+p.Expires)
	}
	return subject, append(text, proposalDecide)
}

// proposalState is the state cell of a proposal-submitted event in a digest.
func proposalState(ev Event) string {
	p := cleanProposal(ev).Proposal
	s := "new proposal " + p.Kind + " from " + proposalFrom(p)
	if p.Expires != "" {
		s += ", expires " + p.Expires
	}
	return s
}

// proposalNote is the line of a digest that counts the new proposals in it and says where to decide; empty
// when it holds none.
func proposalNote(ps []pending) string {
	n := 0
	for _, p := range ps {
		if p.ev.Type == EventProposalSubmitted {
			n++
		}
	}
	if n == 0 {
		return ""
	}
	return strconv.Itoa(n) + " new " + map[bool]string{true: "proposal", false: "proposals"}[n == 1] + ". " + proposalDecide
}

// digestNote joins the notes below the table of a digest with sep.
func digestNote(ps []pending, settled int, sep string) string {
	var notes []string
	if n := proposalNote(ps); n != "" {
		notes = append(notes, n)
	}
	if settled > 0 {
		notes = append(notes, settledNote(settled))
	}
	return strings.Join(notes, sep)
}
