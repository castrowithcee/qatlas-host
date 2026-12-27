package controlcli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/clitext"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

const rekeyAgain = "It is moved at its next contact while the purpose area control is on, or by the next 'sudo qhost control rekey'."

// rekeyNextSteps say what happened on a host whose swap is open and what to do; the keys are the reasons of the
// host service.
var rekeyNextSteps = map[string]string{
	"no-connection":  "No connection to the host. " + rekeyAgain,
	"timeout":        "The host did not answer in time. " + rekeyAgain,
	"invalid-answer": "The host sent no valid answer. " + rekeyAgain,
	"host-key": "The host key is not the one of the pairing, so nothing was sent. Check that host before you trust it; " +
		"if its key changed on purpose, couple again with a new token from it.",
	"rejected": "The host accepts no key of this host any more: its access was removed there. Couple again with a new token from it.",
	"unclear": "The new key was sent without a clear answer, so the host holds the old or the new one. This host keeps both " +
		"and finds out at the next contact. " + rekeyAgain,
	control.HostWaiting: "The host has not admitted this control station yet and was not asked. This host keeps the older key, which the proposal there names; " +
		"it is moved after an administrator there admitted this one.",
	"not-saved": "This host could not keep its state, so nothing was sent. Read the cause with 'journalctl -u qhost', then run 'sudo qhost control rekey' again.",
}

// rekeyRefusals say what to do when the host refused the swap with this code.
var rekeyRefusals = map[string]string{
	control.CodeBadRequest: "The host runs a version of qhost without the swap. Update qhost there, then run 'sudo qhost control rekey' again.",
	control.CodeNotRekeyable: "The key file of that host holds the line of this station more than once or in another form. " +
		"An administrator there removes the station with 'sudo qhost control remove <id>', and you couple again with a new token.",
	control.CodeNotAllowed: "That host does not know this station any more. Couple again with a new token from it.",
}

func newRekeyCommand(program *cobracli.Program, env Env) *cobra.Command {
	var gate *cobracli.Gate
	cmd := &cobra.Command{
		Use:   "rekey",
		Short: "Swap the SSH key of this host as a control station on every coupled host, without coupling again (needs root, but not for your own control station)",
		Long: "This host logs in to the hosts it is coupled to with an SSH key of its own. rekey replaces that key without a new\n" +
			"token: the host service makes a new key and saves it first, keeping the old one. Then it logs in to each coupled host\n" +
			"with the old key over the same connection as always, checks the host key against the pairing, and sends the public half\n" +
			"of the new key and nothing else. The host replaces the old key with the new one in the line of this station in its key\n" +
			"file, and nothing else there changes. This host then logs in with the new key to confirm it; from then on that host\n" +
			"accepts only the new key. A host that is not reached or does not confirm stays open: the old key is kept and still\n" +
			"works there until the host is moved, at its next contact while the purpose area control is on, or by the next rekey.\n" +
			"An old key is deleted once no host holds it. The output names each host with its result and, for an open one, the\n" +
			"reason and the next step. Both sides record the swap in their action log with the id of the station, never a key.\n" +
			"It first shows what it will do, then asks; --confirm skips the question, for scripts and agents.\n\n" +
			"If the key is lost or may be in the hands of someone else, rekey does not help: whoever has the old key could swap it\n" +
			"too. Instead, on each coupled host run 'qhost control list' and remove this station with 'sudo qhost control remove <id>',\n" +
			"then make a new token there with 'sudo qhost control invite' and redeem it here with 'sudo qhost control redeem'." + ownHelp,
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			b, err := env.open(c, "rekey", "control rekey", true)
			if err != nil {
				return err
			}
			defer b.Close()
			w := c.ErrOrStderr()
			show := func() error {
				_, err := fmt.Fprintln(w, "Swap the SSH key of this host as a control station: make a new key, keep the old one "+
					"until no host holds it, and have each coupled host take the new key in place of the old one.")
				return err
			}
			return clitext.ConsentOf(program, gate).Change(w, "Swap the key of this control station on every coupled host now?", show, func() error {
				if err := b.Open(c, false); err != nil {
					return err
				}
				var res control.RekeyResult
				if err := b.Run(c.Context(), control.RekeyTimeout, control.ControlRekeyCommand, nil, &res); err != nil {
					return b.Failure(err)
				}
				_, _ = fmt.Fprintln(w, onThisHost(b, rekeySummary(res)))
				return output.Encode(c.OutOrStdout(), program.Format(), rekeyCollection(b, res.Hosts))
			})
		},
	}
	gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	return cmd
}

func rekeyCollection(b Backend, hosts []control.RekeyHost) output.Collection {
	out := output.Collection{Columns: []string{"name", "station", "result", "reason", "next_step"}}
	for _, h := range hosts {
		row := output.Row{"name": h.Name, "station": h.StationID, "result": "swapped", "reason": "", "next_step": ""}
		if !h.Swapped {
			row["result"], row["reason"], row["next_step"] = "open", h.Reason, onThisHost(b, rekeyNextStep(h))
			if h.Code != "" {
				row["reason"] = h.Reason + " (" + h.Code + ")"
			}
			if text := control.RelayText(h.Reason, h.Detail, h.Direct); text != "" {
				row["next_step"] = text + ". " + row["next_step"].(string)
			}
		}
		out.Rows = append(out.Rows, row)
	}
	return out
}

func rekeyNextStep(h control.RekeyHost) string {
	if r, ok := relaySteps[h.Reason]; ok {
		return r.next + " " + rekeyAgain
	}
	if h.Reason != "refused" {
		return rekeyNextSteps[h.Reason]
	}
	if step, ok := rekeyRefusals[h.Code]; ok {
		return strings.ReplaceAll(step, "<id>", h.StationID)
	}
	return "The host refused the swap. Its action log names the cause. " + rekeyAgain
}

func rekeySummary(res control.RekeyResult) string {
	open := 0
	for _, h := range res.Hosts {
		if !h.Swapped {
			open++
		}
	}
	text := fmt.Sprintf("New key %s. %d of %d coupled hosts hold it now.", res.Fingerprint, len(res.Hosts)-open, len(res.Hosts))
	if open > 0 {
		text += fmt.Sprintf(" %d still accept only an older key, which this host keeps. They are moved at their next contact while the "+
			"purpose area control is on, or by the next 'sudo qhost control rekey'; 'qhost control hosts' shows them.", open)
	}
	return text
}
