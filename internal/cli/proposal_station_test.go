package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/localipc"

	"github.com/castrowithcee/qatlas-host/internal/channeltest"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

func stationProposalInfo() control.ProposalInfo {
	info := hostProposalInfo(demoHostProposalID, control.ProposalOpen)
	info.SubmitterName, info.Station = control.StationProposeUser, "office"
	return info
}

func TestAProposalOfAControlStationNamesItAsTheSubmitter(t *testing.T) {
	newChangeFixture(t, 1000)
	startFakeService(t, fakeHandlers{control.ProposalListCommand: func(json.RawMessage) any { return control.ProposalListResult{} }})
	startFakeHostService(t, fakeHandlers{
		control.ProposalListCommand: func(json.RawMessage) any {
			return control.ProposalListResult{Proposals: []control.ProposalInfo{stationProposalInfo()}}
		},
		control.ProposalShowCommand: func(json.RawMessage) any {
			return control.ProposalShowResult{ProposalInfo: stationProposalInfo(), Content: json.RawMessage(`{"action":"demo.set","args":["alpha","new"]}`)}
		},
	})
	code, stdout, stderr := run(t, "proposal", "list", "--output", "json")
	var rows []map[string]any
	if err := json.Unmarshal([]byte(stdout), &rows); code != 0 || err != nil || len(rows) != 1 || rows[0]["submitter"] != "control station office" {
		t.Fatalf("list: code %d, stdout %q, stderr %q: %v", code, stdout, stderr, err)
	}
	code, stdout, stderr = run(t, "proposal", "show", demoHostProposalID, "--output", "json")
	if m := decode(t, stdout); code != 0 || m["submitter"] != "control station office" || m["station"] != "office" {
		t.Fatalf("show: code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

func TestTheApprovalNamesTheControlStation(t *testing.T) {
	var out bytes.Buffer
	showHostProposal(&out, stationProposalInfo(), "demo.set", hostchange.Plan{Sentence: "Set alpha to new."}, nil)
	if !strings.Contains(out.String(), "from control station office,") {
		t.Fatalf("shown %q", out.String())
	}
}

func TestTheForcedCommandHandsAProposalToTheHostService(t *testing.T) {
	oldEndpoint, oldUser := stationEndpoint, stationProcessUser
	t.Cleanup(func() { stationEndpoint, stationProcessUser = oldEndpoint, oldUser })
	ep := channeltest.Endpoint(t)
	var role string
	stationEndpoint = func(a control.StationAccount) localipc.ServiceEndpoint { role = a.Role; return ep }
	stationProcessUser = func() string { return control.StationProposeUser }
	var got control.StationProposeArgs
	serveFake(t, ep, fakeHandlers{
		control.StationProposeCommand: func(raw json.RawMessage) any {
			_ = json.Unmarshal(raw, &got)
			return control.StationProposal{ID: demoHostProposalID, State: control.ProposalOpen, Action: got.Action, Args: got.Args}
		},
	})
	cmd := newControlServeCommand()
	// More than a station of the role read may send.
	long := strings.Repeat("a", 2<<10)
	var out bytes.Buffer
	cmd.SetIn(strings.NewReader(`{"v":1,"question":"station.propose","args":{"action":"demo.set","args":["` + long + `"]}}` + "\n"))
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"office"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if role != control.StationRolePropose || len(got.Args) != 1 || got.Args[0] != long || !strings.Contains(out.String(), `"ok":true`) {
		t.Fatalf("role %s, args %d, out %.200s", role, len(got.Args), out.String())
	}
}
