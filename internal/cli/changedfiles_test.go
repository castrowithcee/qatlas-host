package cli

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

const demoChangedOption = "--replace-changed=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa:/etc/demo/demo.conf"

// useChangedRefusal registers recipe.configure as an action that refuses a file changed by hand until the option of
// that file is among its arguments.
func useChangedRefusal(t *testing.T) *changeFixture {
	t.Helper()
	f := newChangeFixture(t, 0)
	if err := changeEnv.registry().Register(hostchange.Definition{
		ID: hostchange.ActionRecipeConfigure,
		Plan: func(args []string, _ []byte) (hostchange.Plan, error) {
			return hostchange.Plan{
				Sentence: "Apply the settings.", NotReversible: "demo",
				Commands: []hostchange.Command{{Argv: []string{"demo-set", "conf", "new"}}},
				Capture: func(context.Context) (json.RawMessage, error) {
					if slices.Contains(args, demoChangedOption) {
						return nil, nil
					}
					return nil, &hostchange.RefusedError{Msg: "changed by hand: /etc/demo/demo.conf", Changed: []hostchange.FileChange{{
						Path: "/etc/demo/demo.conf", Version: strings.Repeat("a", 32), Diff: []string{"-mine = 1", "+theirs = 2"}}}}
				},
			}, nil
		},
	}); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestChangeByHandRefusesWithoutTerminalAndReplacesWithTheOption(t *testing.T) {
	f := useChangedRefusal(t)
	for _, extra := range [][]string{nil, {"--agent"}} {
		args := append([]string{"software", "configure", "demo", "--confirm", "--output", "json"}, extra...)
		code, out, errOut := run(t, args...)
		if code == 0 || len(f.w.calls) != 0 {
			t.Fatalf("%v: code %d calls %v", extra, code, f.w.calls)
		}
		changed, _ := decode(t, out)["changed_files"].([]any)
		if len(changed) != 1 {
			t.Fatalf("%v: %s", extra, out)
		}
		file := changed[0].(map[string]any)
		if file["path"] != "/etc/demo/demo.conf" || file["version"] != strings.Repeat("a", 32) || len(file["diff"].([]any)) != 2 {
			t.Fatalf("%v: %v", extra, file)
		}
		for _, want := range []string{"/etc/demo/demo.conf", "-mine = 1", "+theirs = 2"} {
			if !strings.Contains(errOut, want) {
				t.Errorf("%v: stderr lacks %q: %s", extra, want, errOut)
			}
		}
		if agent := len(extra) > 0; strings.Contains(errOut, demoChangedOption) == agent {
			t.Errorf("%v: the option is offered to a person only: %s", extra, errOut)
		}
	}
	for _, args := range [][]string{
		{"software", "configure", "demo"}, {"host", "apply", "recipe.configure", "demo"},
	} {
		code, _, errOut := run(t, append(args, "--replace-changed", strings.TrimPrefix(demoChangedOption, "--replace-changed="), "--confirm")...)
		if code != 0 {
			t.Fatalf("%v: code %d %s", args, code, errOut)
		}
	}
	if len(f.w.calls) != 2 {
		t.Fatalf("executed %v", f.w.calls)
	}
}

func TestHostApplyProposalFindsAChangeByHandBeforeTheApproval(t *testing.T) {
	refusing := useChangedRefusal(t)
	def, _ := changeEnv.registry().Lookup(hostchange.ActionRecipeConfigure)
	env := &hostProposalEnv{content: control.ProposalHostChange{Action: hostchange.ActionRecipeConfigure, Args: []string{"demo"}}}
	f, _ := startHostProposalEnv(t, env)
	if err := changeEnv.registry().Register(def); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := run(t, "host", "apply", "--proposal", demoHostProposalID, "--fingerprint", "fp-one", "--confirm", "--output", "json")
	if code == 0 || decode(t, out)["changed_files"] == nil || env.history() != "show,show" || len(f.w.calls)+len(refusing.w.calls) != 0 {
		t.Fatalf("code %d history %q out %s err %s", code, env.history(), out, errOut)
	}
}
