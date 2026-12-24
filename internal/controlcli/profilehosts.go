package controlcli

import (
	"cmp"
	"fmt"
	"io"
	"slices"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/clitext"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

// profileAgain ends a next step after which the profile is sent again, to that host alone.
const profileAgain = " Then send the profile again to this host only, since every host that is named gets a new proposal."

// directMeans is what assigning a profile directly does, said before it is confirmed.
const directMeans = "Directly means: the host assigns the profile and matches updates, recipes and areas to it without an approval, also " +
	"where it does not permit the group recipes. Administrators, SSH, the firewall and every other change wait for an approval there."

// announceProfile says for each host that takes the profile which way it goes and returns the names of those that assign
// it directly.
// shown, where not nil, are the only hosts that may run it directly.
func announceProfile(w io.Writer, hosts []control.ProfileHost, asProposal bool, shown []string) (direct []string) {
	for _, h := range hosts {
		if h.State != control.ProfileHostReady {
			continue
		}
		name := clitext.Plain(h.Name)
		switch {
		case h.Way != control.ProfileWayDirect:
			_, _ = fmt.Fprintf(w, "%s: the profile is sent as a proposal; that host does not permit this station to assign it without an approval.\n", name)
			writeKeyHint(w, h.Name, control.StationGroupProfiles, h.KeyFingerprint)
		case asProposal:
			_, _ = fmt.Fprintf(w, "%s: the profile is sent as a proposal: --as-proposal asks for one.\n", name)
		case shown != nil && !slices.Contains(shown, h.Name):
			_, _ = fmt.Fprintf(w, "%s: the profile is sent as a proposal, as it was shown.\n", name)
		default:
			_, _ = fmt.Fprintf(w, "%s: the profile is assigned directly, without an approval there.\n", name)
			direct = append(direct, h.Name)
		}
	}
	if len(direct) > 0 {
		_, _ = fmt.Fprintln(w, directMeans)
	}
	return direct
}

// profileHostStep is the next step for a profile on a coupled host, empty when there is none.
func profileHostStep(b Backend, h control.ProfileHost) string {
	list := "'qhost control proposals --host " + clitext.Plain(h.Name) + "'"
	switch h.State {
	case control.ProfileHostRunning, control.ProfileHostFailed, control.ProfileHostDone:
		return orderedStep(h, list)
	case control.ProfileHostUnclear:
		if h.Way == control.ProfileWayDirect {
			return orderedStep(h, list)
		}
	}
	switch h.State {
	case control.ProfileHostReady:
		return ""
	case control.ProfileHostSubmitted:
		return "An administrator of that host reviews and applies it there. " + list + " shows how it stands."
	case control.ProfileHostUnclear:
		return "It may have arrived. Look with " + list + " before you send it again."
	case control.ProfileHostRefused:
		return "Correct what the reason names." + profileAgain
	case control.ProfileHostTooOld:
		return "Update qhost on that host to " + h.NeedsVersion + " or newer." + profileAgain
	case control.ProfileHostFormat:
		return "Update qhost on that host, or give a profile of an earlier format." + profileAgain
	}
	switch h.Code {
	// The words for a single host tell to run the same command again.
	case control.CodeCoupledUnreachable:
		return "Check that the host is on and that its SSH port can be reached from here." + profileAgain
	case control.CodeCoupledTimeout:
		return "Wait a moment." + profileAgain
	case control.CodeCoupledInvalid:
		return "Check the version and the state of qhost on that host with 'qhost doctor' there." + profileAgain
	}
	r, ok := coupledRefusals[h.Code]
	if !ok {
		r, ok = relaySteps[h.Code]
	}
	if !ok {
		return "Correct what the reason names." + profileAgain
	}
	return onThisHost(b, r.next) + profileAgain
}

// orderedStep is profileHostStep for a host that got an order; list names the command that shows its proposals.
func orderedStep(h control.ProfileHost, list string) string {
	order := "'qhost control order " + h.Number + " --host " + clitext.Plain(h.Name) + "'"
	switch {
	case h.State == control.ProfileHostRunning:
		return "Ask with " + order + " how it stands; do not send it again before you know."
	case h.State == control.ProfileHostUnclear:
		return "It may run. Ask with " + order + " or look at that host; do not send it again before you know."
	case h.State == control.ProfileHostFailed:
		return "Why is shown on that host only. " + list + " shows what waits there."
	case h.Run != nil && h.Run.Waiting > 0:
		return "An administrator of that host reviews and applies the rest there. " + list + " shows how it stands."
	}
	return ""
}

// profileHosts are the coupled hosts with what became of a profile there. The structured formats also hold the code behind
// the reason, the version the host needs and the newest format it reads. The id is that of the proposal, also the one of
// the changes that wait after an order.
func profileHosts(b Backend, format output.Format, hosts []control.ProfileHost) output.Collection {
	out := output.Collection{Columns: []string{"name", "group", "state", "way", "id", "aligned", "waiting", "open", "number", "reason", "next_step"}}
	for _, h := range hosts {
		row := output.Row{"name": clitext.Text(format, h.Name), "group": clitext.Text(format, h.Group), "state": h.State, "way": h.Way, "id": h.ID,
			"number": h.Number, "code": h.Code, "needs_version": h.NeedsVersion, "host_format": h.HostFormat,
			"reason": clitext.Text(format, cmp.Or(h.Message, h.Reason)), "next_step": profileHostStep(b, h)}
		if r := h.Run; r != nil {
			row["id"], row["aligned"], row["waiting"], row["open"] = r.Proposal, r.Aligned, r.Waiting, r.Open
		}
		out.Rows = append(out.Rows, row)
	}
	return out
}

// profileSent sums up what was sent and fails when a host did not take the profile.
func profileSent(w io.Writer, hosts []control.ProfileHost) error {
	proposed, assigned := 0, 0
	for _, h := range hosts {
		switch h.State {
		case control.ProfileHostSubmitted:
			proposed++
		case control.ProfileHostDone:
			assigned++
		}
	}
	got := proposed + assigned
	if assigned == 0 && !slices.ContainsFunc(hosts, func(h control.ProfileHost) bool { return h.Way == control.ProfileWayDirect }) {
		_, _ = fmt.Fprintf(w, "%d of %d hosts have the proposal. Nothing changes on a host until an administrator there applies it.\n", got, len(hosts))
	} else {
		_, _ = fmt.Fprintf(w, "%d of %d hosts assigned the profile directly and %d have the proposal.\n", assigned, len(hosts), proposed)
		for _, h := range hosts {
			if h.Run != nil {
				writeProfileRun(w, h.Name, *h.Run)
			}
		}
	}
	if got == len(hosts) {
		return nil
	}
	return &cli.Failure{Code: output.CodeRuntime, Message: fmt.Sprintf("%d of %d hosts did not confirm that they took the profile", len(hosts)-got, len(hosts)),
		NextStep: "Follow next_step of each of them. Nothing is sent again by itself."}
}

// writeProfileRun says what an order for a profile did on host.
func writeProfileRun(w io.Writer, host string, r control.StationProfileRun) {
	_, _ = fmt.Fprintf(w, "%s: %d matched directly, %d waiting for an approval, %d still open.\n", clitext.Plain(host), r.Aligned, r.Waiting, r.Open)
	if r.Waiting > 0 && r.Proposal != "" {
		_, _ = fmt.Fprintf(w, "%s keeps the waiting changes as the proposal %s.\n", clitext.Plain(host), r.Proposal)
	} else if r.Waiting > 0 {
		_, _ = fmt.Fprintf(w, "%s lists no proposal for the waiting changes yet.\n", clitext.Plain(host))
	}
}
