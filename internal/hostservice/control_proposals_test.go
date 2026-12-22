package hostservice

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
	"github.com/castrowithcee/qatlas-host/internal/host/hostproposal"
	"github.com/castrowithcee/qatlas-host/internal/host/hostservices"
	"github.com/castrowithcee/qatlas-host/internal/pairclient/pairclienttest"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
)

// coupledFixture is the service of a station whose peer is an administrator, coupled as "office" to a fake host.
type coupledFixture struct {
	env  env
	host *pairclienttest.Host
	name string
}

// startCoupled starts the station with a pairing of role to a host that answers with answer.
func startCoupled(t *testing.T, areaOn bool, role string, answer func(line string) []byte, mutate func(*pairings.Pairing)) coupledFixture {
	t.Helper()
	return startCoupledAs(t, 4100, areaOn, role, answer, mutate)
}

// startCoupledAs is startCoupled with the account of uid as the peer.
func startCoupledAs(t *testing.T, uid uint32, areaOn bool, role string, answer func(line string) []byte, mutate func(*pairings.Pairing)) coupledFixture {
	t.Helper()
	var f coupledFixture
	area := areaFile(t, areaOn)
	f.env = startCfg(t, func(net.Conn) (uint32, error) { return uid, nil }, func(stateDir string, c *Config) {
		if err := os.MkdirAll(stateDir, 0o700); err != nil {
			t.Fatal(err)
		}
		signer, err := pairings.LoadOrCreateKey(pairings.Folder(stateDir))
		if err != nil {
			t.Fatal(err)
		}
		f.host = pairclienttest.Start(t, pairclienttest.Options{Invite: signer.PublicKey(), Role: role, MaxLines: 3, Answer: answer})
		p := pairings.Pairing{Address: f.host.Address, Port: f.host.Port, HostKeyType: f.host.KeyType, HostKeyFingerprint: f.host.Fingerprint,
			ID: "office", Role: role, PairedAt: serviceNow}
		if mutate != nil {
			mutate(&p)
		}
		f.name = net.JoinHostPort(p.Address, itoa(p.Port))
		if err := pairings.Open(pairings.Folder(stateDir)).Add(p); err != nil {
			t.Fatal(err)
		}
		c.areaFile = area
		c.hostsTicker = func(time.Duration) (<-chan time.Time, func()) { return make(chan time.Time), func() {} }
	})
	return f
}

// asHost answers a line as the forced command of the station office does on the host p.
func asHost(p proposing) func(line string) []byte {
	return func(line string) []byte {
		var req struct {
			Question string          `json:"question"`
			Args     json.RawMessage `json:"args"`
		}
		_ = json.Unmarshal([]byte(line), &req)
		var args any
		if len(req.Args) > 0 {
			args = req.Args
		}
		resp := control.Response{V: control.Version}
		err := ask(context.Background(), p.endpoint, "office", req.Question, args, &resp.Result)
		if resp.OK = err == nil; err != nil && !errors.As(err, &resp.Error) {
			return []byte("broken\n")
		}
		raw, _ := json.Marshal(resp)
		return append(raw, '\n')
	}
}

func always(answer string) func(string) []byte { return func(string) []byte { return []byte(answer) } }

// coupledEntries returns the entries of the action log about the proposals on a coupled host, newest first.
func coupledEntries(t *testing.T, e env) []auditlog.Entry {
	t.Helper()
	var out []auditlog.Entry
	for _, r := range e.entries(t) {
		switch r.Entry.Action {
		case auditlog.OperationControlPropose, auditlog.OperationControlWithdraw, auditlog.OperationControlProposals:
			out = append(out, r.Entry)
		}
	}
	return out
}

func TestEveryChangeArrivesOnACoupledHostAndIsListed(t *testing.T) {
	host := startProposing(t, "office")
	f := startCoupled(t, true, control.StationRolePropose, asHost(host), nil)
	want := map[string]control.ControlProposeArgs{
		"packages.upgrade":              {Host: f.name, Updates: true, Reason: "monthly maintenance"},
		"recipe.install restic":         {Host: f.name, Recipe: "restic"},
		"service.restart nginx.service": {Host: f.name, RestartService: "nginx.service"},
	}
	for change, args := range want {
		got := f.propose(t, args)
		if sent := strings.Join(append([]string{got.Action}, got.Args...), " "); sent != change || got.State != control.ProposalOpen || got.Reason != args.Reason {
			t.Fatalf("%s: %+v", change, got)
		}
	}
	var list control.StationProposalsResult
	if err := f.env.do(control.ControlProposalsCommand, control.ControlProposalsArgs{Host: f.name}, &list); err != nil || len(list.Proposals) != len(want) {
		t.Fatalf("list = %+v, %v", list, err)
	}
	if files, _ := filepath.Glob(filepath.Join(f.env.stateDir, "proposals", "*")); len(files) != 0 {
		t.Errorf("the station stored %v", files)
	}
}

func (f coupledFixture) propose(t *testing.T, a control.ControlProposeArgs) control.StationProposal {
	t.Helper()
	var out control.StationProposal
	if err := f.env.do(control.ControlProposeCommand, a, &out); err != nil {
		t.Fatalf("%+v: %v", a, err)
	}
	return out
}

func TestAWithdrawalWorksOnceAndTheLogNamesNoContent(t *testing.T) {
	f := startCoupled(t, true, control.StationRolePropose, asHost(startProposing(t, "office")), nil)
	sent := f.propose(t, control.ControlProposeArgs{Host: f.name, RestartService: "nginx.service", Reason: "monthly maintenance"})
	withdraw := control.ControlWithdrawArgs{Host: f.name, ID: sent.ID}
	var gone control.StationProposal
	if err := f.env.do(control.ControlWithdrawCommand, withdraw, &gone); err != nil || gone.State != control.ProposalWithdrawn {
		t.Fatalf("withdraw = %+v, %v", gone, err)
	}
	err := f.env.do(control.ControlWithdrawCommand, withdraw, nil)
	wantCode(t, err, control.CodeCoupledRefused)
	if !strings.Contains(err.Error(), "the proposal is withdrawn, not open") {
		t.Fatalf("refusal = %v", err)
	}
	var got []string
	for _, e := range coupledEntries(t, f.env) {
		if e.Station != "office" || *e.ClientUID != 4100 {
			t.Errorf("entry = %+v", e)
		}
		got = append(got, e.Action+" "+e.ErrorCode)
	}
	if want := []string{"control.withdraw " + control.CodeCoupledRefused, "control.withdraw ", "control.propose "}; !slices.Equal(got, want) {
		t.Errorf("log = %q", got)
	}
	noSecretInLog(t, f.env, "monthly maintenance", "nginx.service", sent.ID, f.host.Address)
}

func TestAProposalNeedsTheAreaAPairingAndTheRolePropose(t *testing.T) {
	commands := func(f coupledFixture, name string) map[string]any {
		return map[string]any{control.ControlProposeCommand: control.ControlProposeArgs{Host: name, Updates: true},
			control.ControlWithdrawCommand:  control.ControlWithdrawArgs{Host: name, ID: "h-0123456789abcdef"},
			control.ControlProposalsCommand: control.ControlProposalsArgs{Host: name}}
	}
	check := func(f coupledFixture, name, code, station string) {
		t.Helper()
		for command, args := range commands(f, name) {
			wantCode(t, f.env.do(command, args, nil), code)
			if e := coupledEntries(t, f.env)[0]; e.Action != command || e.ErrorCode != code || e.Station != station {
				t.Errorf("entry = %+v", e)
			}
		}
	}
	off := startCoupled(t, false, control.StationRolePropose, always("x\n"), nil)
	check(off, off.name, control.CodeControlAreaOff, "")
	on := startCoupled(t, true, control.StationRolePropose, always(hostStatusAnswer), nil)
	check(on, "192.0.2.1", control.CodeNotCoupled, "")
	read := startCoupled(t, true, control.StationRoleRead, always(hostStatusAnswer), nil)
	check(read, read.name, control.CodeCoupledReadOnly, "office")
	for _, f := range []coupledFixture{off, on, read} {
		if sent := proposalLines(f.host); sent != 0 {
			t.Errorf("%d questions about proposals were sent", sent)
		}
	}
}

// proposalLines counts the questions about proposals the host read so far; the rounds of the service ask others.
func proposalLines(h *pairclienttest.Host) int {
	n := 0
	for {
		select {
		case l := <-h.Lines:
			if strings.Contains(l, `"station.`) {
				n++
			}
		default:
			return n
		}
	}
}

func TestTheOutcomeOfAProposalHasACodeOfItsOwn(t *testing.T) {
	refuse := func(code string) string { return `{"v":1,"error":{"code":"` + code + `","message":"x"}}` + "\n" }
	for name, c := range map[string]struct {
		answer string
		mutate func(*pairings.Pairing)
		code   string
		sent   int
	}{
		"another host key": {"x\n", func(p *pairings.Pairing) { p.HostKeyFingerprint = "SHA256:other" }, control.CodeHostKeyMismatch, 0},
		"no connection":    {"x\n", func(p *pairings.Pairing) { p.Port = 1 }, control.CodeCoupledUnreachable, 0},
		"older version":    {refuse(control.CodeNotAllowed), nil, control.CodeCoupledUnsupported, 1},
		"refused":          {refuse(control.CodeProposalLimit), nil, control.CodeCoupledRefused, 1},
		"nonsense":         {"x\n", nil, control.CodeCoupledUnclear, 1},
	} {
		t.Run(name, func(t *testing.T) {
			f := startCoupled(t, true, control.StationRolePropose, always(c.answer), c.mutate)
			wantCode(t, f.env.do(control.ControlProposeCommand, control.ControlProposeArgs{Host: f.name, Updates: true}, nil), c.code)
			if sent := proposalLines(f.host); sent != c.sent {
				t.Errorf("sent %d times, want %d", sent, c.sent)
			}
		})
	}
}

func TestAProposalNamesOneChangeOfTheThree(t *testing.T) {
	f := startCoupled(t, true, control.StationRolePropose, always("x\n"), nil)
	for _, a := range []control.ControlProposeArgs{
		{}, {Updates: true, Recipe: "restic"}, {Recipe: "restic", RestartService: "nginx.service"}, {Recipe: "--all"}, {Recipe: "restic key=value"},
		{RestartService: "nginx"}, {RestartService: "-x.service"}, {RestartService: "a b.service"}, {RestartService: "ssh.socket"},
		{Updates: true, Reason: strings.Repeat("a", control.ProposalMaxReasonChars+1)},
	} {
		a.Host = f.name
		wantCode(t, f.env.do(control.ControlProposeCommand, a, nil), control.CodeInvalid)
	}
	wantCode(t, f.env.do(control.ControlWithdrawCommand, control.ControlWithdrawArgs{Host: f.name, ID: "p-1"}, nil), control.CodeInvalid)
	for _, raw := range []string{`{"host":"x","action":"host.reboot"}`, `{"host":"x","updates":true,"args":["y"]}`} {
		wantCode(t, f.env.do(control.ControlProposeCommand, json.RawMessage(raw), nil), control.CodeBadRequest)
	}
	if sent := proposalLines(f.host); sent != 0 {
		t.Errorf("%d questions were sent", sent)
	}
}

// The station builds without the host administration, so it names the actions itself; this holds them to the check.
func TestEveryChangeOfAStationPassesTheCheckOfProposals(t *testing.T) {
	for _, a := range []control.ControlProposeArgs{{Updates: true}, {Recipe: "restic"}, {RestartService: "nginx.service"}, {RestartService: "demo" + "@" + "one.service"}} {
		var sent control.StationProposeArgs
		f := startCoupled(t, true, control.StationRolePropose, func(line string) []byte {
			var req struct{ Args control.StationProposeArgs }
			if _ = json.Unmarshal([]byte(line), &req); req.Args.Action != "" {
				sent = req.Args
			}
			return []byte("x\n")
		}, nil)
		a.Host = f.name
		wantCode(t, f.env.do(control.ControlProposeCommand, a, nil), control.CodeCoupledUnclear)
		if _, err := hostproposal.Default().Check(sent.Action, sent.Args, sent.Keys); err != nil {
			t.Errorf("%+v: %v", sent, err)
		}
		if a.RestartService != "" && hostservices.ValidUnit(a.RestartService) != nil {
			t.Errorf("%s is no unit", a.RestartService)
		}
	}
}
