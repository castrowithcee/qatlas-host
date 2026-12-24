package cli

import (
	"context"
	"encoding/json"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/proposals"
)

// deviceProposal is a proposal of the control station office for another device as the host service stores it.
func deviceProposal(t *testing.T, kind string, a hostchange.Admission) control.ProposalShowResult {
	t.Helper()
	store := proposals.New(t.TempDir(), "", nil, slog.New(slog.DiscardHandler), func(_ context.Context, _ string, content json.RawMessage) (any, *control.Error) {
		return content, nil
	}, proposals.IDPrefix(control.HostProposalIDPrefix))
	content, err := json.Marshal(control.ProposalHostChange{Action: hostchange.ActionControlAdmit, Args: a.Args()})
	if err != nil {
		t.Fatal(err)
	}
	p, err := store.SubmitAs(t.Context(), proposals.Submitter{UID: 4301, Station: "office"}, control.ProposalSubmitArgs{Kind: kind, Content: content, Reason: "second device"})
	if err != nil {
		t.Fatal(err)
	}
	return p.ProposalShowResult
}

func laptop(t *testing.T) hostchange.Admission {
	t.Helper()
	return hostchange.Admission{ID: "laptop", Role: "read", Key: strings.Fields(demoPublicKey(t))[1], By: "office"}
}

// startDeviceProposal is a host service that shows shown, and the action control.admit with an invented plan.
func startDeviceProposal(t *testing.T, shown control.ProposalShowResult) (*changeFixture, *control.ProposalResultArgs) {
	t.Helper()
	f := newChangeFixture(t, 0)
	useControllingTerminal(t, true)
	if err := changeEnv.registry().Register(hostchange.Definition{
		ID: hostchange.ActionControlAdmit,
		Plan: func(args []string, _ []byte) (hostchange.Plan, error) {
			return hostchange.Plan{Sentence: "Admit " + args[0] + ".", Commands: []hostchange.Command{{Argv: append([]string{"demo-set"}, args...)}},
				Capture: func(context.Context) (json.RawMessage, error) { return json.RawMessage(`{}`), nil }}, nil
		},
		Inverse: func(json.RawMessage) (hostchange.Plan, error) { return hostchange.Plan{Sentence: "Take it back."}, nil },
	}); err != nil {
		t.Fatal(err)
	}
	startFakeService(t, fakeHandlers{})
	result := &control.ProposalResultArgs{}
	startFakeHostService(t, fakeHandlers{
		control.ProposalShowCommand:    func(json.RawMessage) any { return shown },
		control.ProposalApproveCommand: func(json.RawMessage) any { return shown.ProposalInfo },
		control.ProposalResultCommand: func(raw json.RawMessage) any {
			_ = json.Unmarshal(raw, result)
			return shown.ProposalInfo
		},
	})
	return f, result
}

func TestApplyingADeviceProposalRunsTheShownAdmission(t *testing.T) {
	a := laptop(t)
	shown := deviceProposal(t, control.ProposalKindStationDevice, a)
	f, result := startDeviceProposal(t, shown)
	useStdin(t, strings.NewReader(""))
	if code, out, errOut := run(t, "proposal", "show", shown.ID, "--output", "json"); code != 0 || !strings.Contains(out, a.Fingerprint()) {
		t.Fatalf("show: code %d, %q, %q", code, out, errOut)
	} else if m := decode(t, out); m["device"] != "laptop" || m["device_role"] != "read" || m["device_proposed_by"] != "office" ||
		m["device_fingerprint"] != a.Fingerprint() || !strings.Contains(m["warning"].(string), "access to this host") {
		t.Fatalf("show %v", m)
	}
	if code, _, errOut := run(t, "host", "apply", "--proposal", shown.ID, "--fingerprint", shown.Fingerprint); code != 2 || len(f.w.calls) != 0 {
		t.Fatalf("without --confirm: code %d, ran %v, %q", code, f.w.calls, errOut)
	}
	code, _, errOut := run(t, "host", "apply", "--proposal", shown.ID, "--fingerprint", shown.Fingerprint, "--confirm")
	if code != 0 || !result.Applied || !strings.Contains(errOut, "from control station office") {
		t.Fatalf("code %d, result %+v, stderr %q", code, result, errOut)
	}
	if want := "demo-set " + strings.Join(a.Args(), " "); !slices.Equal(f.w.calls, []string{want}) {
		t.Fatalf("ran %v, want %q", f.w.calls, want)
	}
}

func TestADeviceProposalThatIsNotWhatWasReviewedIsRefused(t *testing.T) {
	a := laptop(t)
	otherKey := deviceProposal(t, control.ProposalKindStationDevice, a)
	otherKey.Content = json.RawMessage(strings.Replace(string(otherKey.Content), a.Key, laptop(t).Key, 1))
	otherStation := deviceProposal(t, control.ProposalKindStationDevice, a)
	otherStation.Station = "desk"
	foreign := a
	foreign.By = "desk"
	for name, shown := range map[string]control.ProposalShowResult{
		"another key under the reviewed fingerprint": otherKey,
		"another station":                   otherStation,
		"a station that names another one":  deviceProposal(t, control.ProposalKindStationDevice, foreign),
		"as an ordinary change of the host": deviceProposal(t, control.ProposalKindHostChange, a),
	} {
		t.Run(name, func(t *testing.T) {
			f, result := startDeviceProposal(t, shown)
			useStdin(t, strings.NewReader(""))
			code, _, errOut := run(t, "host", "apply", "--proposal", shown.ID, "--fingerprint", shown.Fingerprint, "--confirm")
			if code == 0 || len(f.w.calls) != 0 || result.Applied || !strings.Contains(errOut, "does not pass the check") {
				t.Fatalf("code %d, ran %v, %q", code, f.w.calls, errOut)
			}
		})
	}
}

func TestADeviceIsAdmittedOnlyForAProposalAndNeverByAnAgent(t *testing.T) {
	a := laptop(t)
	shown := deviceProposal(t, control.ProposalKindStationDevice, a)
	f, _ := startDeviceProposal(t, shown)
	useStdin(t, strings.NewReader(""))
	for name, args := range map[string][]string{
		"without a proposal":    append([]string{"host", "apply", hostchange.ActionControlAdmit, "--confirm", "--yes"}, a.Args()...),
		"by an agent":           {"--agent", "host", "apply", "--proposal", shown.ID, "--fingerprint", shown.Fingerprint, "--confirm"},
		"with proposal approve": {"proposal", "approve", shown.ID, "--fingerprint", shown.Fingerprint, "--confirm"},
	} {
		if code, _, _ := run(t, args...); code == 0 || len(f.w.calls) != 0 {
			t.Errorf("%s: code %d, ran %v", name, code, f.w.calls)
		}
	}
}
