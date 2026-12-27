package controlcli

import (
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/clitext"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

// sendAsked gets the yes for an order that runs directly on a coupled host, which was said before, and sends it. After the
// answer of a person look says once more which key the host holds of this station and why the order would need an
// approval; when that is not what it was, nothing is sent.
func sendAsked(c *cobra.Command, yes clitext.Consent, question, key string, look func() (key, why string, err error), send func() error) error {
	saidBefore := func() error { return nil }
	return yes.Change(c.ErrOrStderr(), question, saidBefore, func() error {
		if !yes.Given() {
			switch now, why, err := look(); {
			case err != nil:
				return err
			case now != key || why != "":
				return clitext.UsageFailure("what that host permits, or the key of this station there, changed while you were asked; nothing was sent",
					"Run the command again; it says anew whether the change runs directly.")
			}
		}
		return send()
	})
}

// tableText is the collection as a person reads it before the question. Standard output keeps the result alone.
func tableText(c output.Collection) (string, error) {
	var b strings.Builder
	err := output.Encode(&b, output.FormatTable, c)
	return b.String(), err
}

// sendStackOrderAsked is sendAsked for an order on a stack.
func sendStackOrderAsked(c *cobra.Command, program *cobracli.Program, b Backend, yes clitext.Consent, order control.ControlStackOrderArgs, key string) error {
	verb := stackActionsByName[order.Action].verb
	if order.Container != "" {
		verb = "restart the container " + clitext.Plain(order.Container) + " of"
	}
	question := "Let " + clitext.Plain(order.Host) + " " + verb + " the stack " + clitext.Plain(order.Stack) + " of the engine " + clitext.Plain(order.Engine) + " now?"
	look := func() (now, why string, err error) {
		allowed := control.StationStackAllowed{}
		if now, err = stationKey(c, b, order.Host); err == nil {
			allowed, why, err = stackPermission(c, b, order.Host, order.Engine, order.Stack, order.Action)
		}
		if why == "" && order.Container != "" && !slices.Contains(allowed.Containers, order.Container) {
			why = "that host names no such container any more"
		}
		return now, why, err
	}
	return sendAsked(c, yes, question, key, look, func() error { return sendStackOrder(c, program, b, order, key) })
}
