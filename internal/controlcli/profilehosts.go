package controlcli

import (
	"fmt"
	"io"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/clitext"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

// profileAgain ends a next step after which the profile is sent again, to that host alone.
const profileAgain = " Then send the profile again to this host only, since every host that is named gets a new proposal."

// profileHostStep is the next step for a profile on a coupled host, empty when there is none.
func profileHostStep(b Backend, h control.ProfileHost) string {
	list := "'qhost control proposals --host " + clitext.Plain(h.Name) + "'"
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

// profileHosts are the coupled hosts with what became of a profile there. The structured formats also hold the code behind
// the reason, the version the host needs and the newest format it reads.
func profileHosts(b Backend, format output.Format, hosts []control.ProfileHost) output.Collection {
	out := output.Collection{Columns: []string{"name", "group", "state", "id", "reason", "next_step"}}
	for _, h := range hosts {
		out.Rows = append(out.Rows, output.Row{"name": clitext.Text(format, h.Name), "group": clitext.Text(format, h.Group), "state": h.State, "id": h.ID,
			"code": h.Code, "needs_version": h.NeedsVersion, "host_format": h.HostFormat, "reason": clitext.Text(format, h.Message), "next_step": profileHostStep(b, h)})
	}
	return out
}

// profileSent sums up what was sent and fails when a host did not get the profile.
func profileSent(w io.Writer, hosts []control.ProfileHost) error {
	got := 0
	for _, h := range hosts {
		if h.State == control.ProfileHostSubmitted {
			got++
		}
	}
	_, _ = fmt.Fprintf(w, "%d of %d hosts have the proposal. Nothing changes on a host until an administrator there applies it.\n", got, len(hosts))
	if got == len(hosts) {
		return nil
	}
	return &cli.Failure{Code: output.CodeRuntime, Message: fmt.Sprintf("%d of %d hosts did not confirm that they have the proposal", len(hosts)-got, len(hosts)),
		NextStep: "Follow next_step of each of them. Nothing is sent again by itself."}
}
