package hostservice

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
	"github.com/castrowithcee/qatlas-host/internal/proposals"
	"github.com/castrowithcee/qatlas-host/internal/stationkeys"
)

// proposing is a host service with control stations of the role propose whose peer the test chooses.
type proposing struct {
	env
	peer *atomic.Uint32
}

// startProposing starts a service for the account of the role propose with the stations ids.
func startProposing(t *testing.T, ids ...string) proposing {
	t.Helper()
	peer := &atomic.Uint32{}
	peer.Store(proposeUID)
	socket, _ := fakeHelper(t, result(t, struct{}{}))
	p := proposing{peer: peer, env: startCfg(t, func(net.Conn) (uint32, error) { return peer.Load(), nil }, func(_ string, c *Config) {
		c.helperSocket = socket
		c.inviteTicker = func(time.Duration) (<-chan time.Time, func()) { return nil, func() {} }
		writeStationKeys(t, c.stationHomes[control.StationRolePropose], ids...)
	})}
	return p
}

// as runs f with the peer uid.
func (p proposing) as(uid uint32, f func() error) error {
	old := p.peer.Swap(uid)
	defer p.peer.Store(old)
	return f()
}

func (p proposing) propose(id string, args control.StationProposeArgs) (control.StationProposal, error) {
	var out control.StationProposal
	err := ask(context.Background(), p.endpoint, id, control.StationProposeCommand, args, &out)
	return out, err
}

func (p proposing) withdraw(id, proposal string) (control.StationProposal, error) {
	var out control.StationProposal
	err := ask(context.Background(), p.endpoint, id, control.StationWithdrawCommand, control.ProposalIDArgs{ID: proposal}, &out)
	return out, err
}

func (p proposing) list(t *testing.T, id string) []control.StationProposal {
	t.Helper()
	var out control.StationProposalsResult
	if err := ask(context.Background(), p.endpoint, id, control.StationProposalsCommand, nil, &out); err != nil || out.More {
		t.Fatalf("list of %s = %+v, %v", id, out, err)
	}
	return out.Proposals
}

var lock = control.StationProposeArgs{Action: "user.lock", Args: []string{"example-reader"}, Reason: "has left\nthe team"}

func TestAStationOfTheRoleReadHasNoQuestionAboutProposalsOrOrders(t *testing.T) {
	e := start(t, stationUID)
	questions := []struct {
		command string
		args    any
	}{{control.StationProposeCommand, lock}, {control.StationWithdrawCommand, control.ProposalIDArgs{ID: "h-0123456789abcdef"}}, {control.StationProposalsCommand, nil}, {control.StationDeviceCommand, control.StationDeviceArgs{Name: "laptop", Role: "read"}},
		{control.StationProfileCommand, control.StationProfileArgs{Layer: "role"}},
		{control.StationOrderCommand, control.StationOrderArgs{Order: []byte("{}")}}, {control.StationOrderStatusCommand, control.StationOrderStatusArgs{Number: "0"}}, {control.StationPermissionsCommand, nil},
		{control.StationOrdersCommand, nil}}
	if len(questions) != len(control.StationProposalQuestions())+len(control.StationOrderQuestions()) {
		t.Fatal("a question about proposals or orders is not tested")
	}
	for _, q := range questions {
		var out json.RawMessage
		wantCode(t, ask(context.Background(), e.endpoint, testStation, q.command, q.args, &out), control.CodeNotAllowed)
		if out != nil {
			t.Fatalf("%s answered %s", q.command, out)
		}
	}
	got := e.entries(t)
	if len(got) != len(questions) {
		t.Fatalf("log = %+v", got)
	}
	for _, r := range got {
		if en := r.Entry; en.Action != auditlog.OperationControlRefuse || en.ErrorCode != control.CodeNotAllowed || en.Station != testStation ||
			en.ClientUID == nil || *en.ClientUID != stationUID {
			t.Fatalf("entry = %+v", en)
		}
	}
	if files, _ := filepath.Glob(filepath.Join(e.stateDir, "proposals", "*")); len(files) != 0 {
		t.Fatalf("stored %v", files)
	}
}

func TestNobodyOfTheHostHasTheQuestionsOfTheStations(t *testing.T) {
	for _, uid := range []uint32{0, 4100} {
		e := start(t, uid)
		for _, q := range append(control.StationProposalQuestions(), control.StationOrderQuestions()...) {
			wantCode(t, e.do(q, nil, nil), control.CodeUnknownCommand)
		}
	}
}

// decide lets root approve failed, whose change then fails with message, and reject rejected with reason.
func (p proposing) decide(t *testing.T, failed, message, rejected, reason string) control.ProposalShowResult {
	t.Helper()
	p.peer.Store(0)
	defer p.peer.Store(proposeUID)
	var shown control.ProposalShowResult
	if err := p.do(control.ProposalShowCommand, control.ProposalIDArgs{ID: failed}, &shown); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		command string
		args    any
	}{
		{control.ProposalApproveCommand, control.ProposalApproveArgs{ID: failed, Fingerprint: shown.Fingerprint}},
		{control.ProposalResultCommand, control.ProposalResultArgs{ID: failed, Fingerprint: shown.Fingerprint, Message: message}},
		{control.ProposalRejectCommand, control.ProposalRejectArgs{ID: rejected, Reason: reason}},
	} {
		if err := p.do(c.command, c.args, nil); err != nil {
			t.Fatalf("%s: %v", c.command, err)
		}
	}
	return shown
}

func TestAStationProposesAndReadsWhatItSent(t *testing.T) {
	p := startProposing(t, "office")
	sent, err := p.propose("office", lock)
	if err != nil || sent.State != control.ProposalOpen || sent.Action != lock.Action || !slices.Equal(sent.Args, lock.Args) ||
		sent.Reason != "has left the team" || !strings.HasPrefix(sent.ID, control.HostProposalIDPrefix) {
		t.Fatalf("propose = %+v, %v", sent, err)
	}
	if got := p.list(t, "office"); len(got) != 1 || !reflect.DeepEqual(got[0], sent) {
		t.Fatalf("list = %+v, want %+v", got, sent)
	}
	want := []string{auditlog.OperationProposalRead, auditlog.OperationProposalSubmit}
	got := p.entries(t)
	if len(got) != len(want) {
		t.Fatalf("log = %+v", got)
	}
	for i, r := range got {
		if r.Entry.Action != want[i] || r.Entry.Station != "office" || r.Entry.Result != auditlog.ResultSuccess || *r.Entry.ClientUID != proposeUID {
			t.Fatalf("entry = %+v", r.Entry)
		}
	}
}

func TestRootDecidesAndTheStationReadsTheStateButNotWhyAChangeFailed(t *testing.T) {
	p := startProposing(t, "office")
	var ids []string
	for range 2 {
		sent, err := p.propose("office", lock)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, sent.ID)
	}
	shown := p.decide(t, ids[0], "/etc/example is missing", ids[1], "not now")
	if shown.Station != "office" || shown.SubmitterUID != proposeUID || shown.Kind != control.ProposalKindHostChange {
		t.Fatalf("root sees %+v", shown)
	}
	var raw json.RawMessage
	if err := ask(context.Background(), p.endpoint, "office", control.StationProposalsCommand, nil, &raw); err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"/etc/example", "uid", "fingerprint", control.StationProposeUser} {
		if strings.Contains(string(raw), secret) {
			t.Errorf("the list holds %q: %s", secret, raw)
		}
	}
	want := map[string][2]string{ids[0]: {control.ProposalFailed, ""}, ids[1]: {control.ProposalRejected, "not now"}}
	for _, s := range p.list(t, "office") {
		if want[s.ID] != [2]string{s.State, s.Message} || s.Decided.IsZero() {
			t.Errorf("list holds %+v", s)
		}
		delete(want, s.ID)
	}
	if len(want) != 0 {
		t.Errorf("not in the list: %v", want)
	}
}

func TestAStationProposesOnlyWhatMayBeProposed(t *testing.T) {
	p := startProposing(t, "office")
	for _, a := range []control.StationProposeArgs{
		{}, {Action: "host.reboot"}, {Action: "user.set-admin", Args: []string{"example-reader", "on"}}, {Action: "no.such-action"},
		{Action: "control.invite", Args: []string{"other", "20300101000000Z", "AAAA", "propose"}}, {Action: "control.remove", Args: []string{"other"}},
		{Action: "user.create", Args: []string{"example-new", "admin"}}, {Action: "user.lock", Args: []string{"example-reader; id"}},
		{Action: "user.lock", Args: lock.Args, Reason: strings.Repeat("a", control.ProposalMaxReasonChars+1)},
	} {
		_, err := p.propose("office", a)
		wantCode(t, err, control.CodeInvalid)
	}
	for _, raw := range []string{
		`{"action":"user.lock","args":["example-reader"],"kind":"command"}`, `{"commands":["id"],"reason":"x"}`,
		`{"kind":"host-change","content":{"action":"user.lock","args":["example-reader"]}}`, `{"action":"user.lock","args":["example-reader"],"station":"other"}`,
		`{"action":"user.create","args":["example-new"],"password":"` + exampleSecret + `"}`,
	} {
		wantCode(t, ask(context.Background(), p.endpoint, "office", control.StationProposeCommand, json.RawMessage(raw), nil), control.CodeBadRequest)
	}
	wantCode(t, ask(context.Background(), p.endpoint, "office", control.StationProposalsCommand, struct{}{}, nil), control.CodeBadRequest)
	// The commands of the users of the host stay out of reach.
	for _, c := range []string{control.ProposalSubmitCommand, control.ProposalListCommand, control.ProposalApproveCommand} {
		wantCode(t, ask(context.Background(), p.endpoint, "office", c, nil, nil), control.CodeNotAllowed)
	}
	if got := p.list(t, "office"); len(got) != 0 {
		t.Fatalf("stored %+v", got)
	}
}

func TestTheSizeOfARequestToTheHostServiceFollowsTheRole(t *testing.T) {
	big := func(n int) control.StationProposeArgs {
		return control.StationProposeArgs{Action: "user.lock", Args: []string{strings.Repeat("a", n)}}
	}
	p := startProposing(t, "office")
	_, err := p.propose("office", big(control.ProposalMaxBytes-100))
	wantCode(t, err, control.CodeInvalid) // it was read: no user has such a name
	_, err = p.propose("office", big(control.ProposalMaxBytes))
	wantCode(t, err, control.CodeTooLarge)
	e := start(t, stationUID)
	wantCode(t, ask(context.Background(), e.endpoint, testStation, control.StationProposeCommand, big(1<<10), nil), control.CodeTooLarge)
}

func TestAStationNeitherSeesNorWithdrawsTheProposalsOfOthers(t *testing.T) {
	p := startProposing(t, "office", "desk")
	mine, err := p.propose("office", lock)
	if err != nil {
		t.Fatal(err)
	}
	var local control.ProposalInfo
	if err := p.as(4100, func() error {
		return p.do(control.ProposalSubmitCommand, submitArgs(t, control.ProposalHostChange{Action: lock.Action, Args: lock.Args}), &local)
	}); err != nil || local.Station != "" {
		t.Fatalf("local = %+v, %v", local, err)
	}
	for _, id := range []string{mine.ID, local.ID, "h-0000000000000000"} {
		_, err := p.withdraw("desk", id)
		wantCode(t, err, control.CodeNotFound)
	}
	if got := p.list(t, "desk"); len(got) != 0 {
		t.Fatalf("desk sees %+v", got)
	}
	if got := p.list(t, "office"); len(got) != 1 || got[0].ID != mine.ID {
		t.Fatalf("office sees %+v", got)
	}
	if got, err := p.withdraw("office", mine.ID); err != nil || got.State != control.ProposalWithdrawn {
		t.Fatalf("withdraw = %+v, %v", got, err)
	}
	withdrawn := 0
	for _, r := range p.entries(t) {
		if en := r.Entry; en.Action == auditlog.OperationProposalWithdraw && en.Station != "" {
			withdrawn++
		}
	}
	if withdrawn != 4 {
		t.Fatalf("%d withdrawals in the log", withdrawn)
	}
}

func TestAListTooLargeForAnAnswerLeavesOutTheOldest(t *testing.T) {
	content, _ := json.Marshal(control.ProposalHostChange{Action: lock.Action, Args: []string{strings.Repeat("<", 60<<10)}})
	own := make([]proposals.Owned, 5)
	for i := range own {
		own[i].ID, own[i].Content = string(rune('a'+i)), content
	}
	res, err := reduceProposals(own)
	if err != nil || !res.More || len(res.Proposals) == 0 || len(res.Proposals) == len(own) || res.Proposals[0].ID != "a" {
		t.Fatalf("%d proposals, more %v, %v", len(res.Proposals), res.More, err)
	}
	raw, _ := json.Marshal(res)
	if err := control.WriteFrame(io.Discard, control.Response{V: control.Version, OK: true, Result: raw}, control.MaxResponseBytes); err != nil {
		t.Fatal(err)
	}
}

func TestTheLimitOfOpenProposalsCountsEachStation(t *testing.T) {
	p := startProposing(t, "office", "desk")
	for range control.ProposalMaxOpen {
		if _, err := p.propose("office", lock); err != nil {
			t.Fatal(err)
		}
	}
	_, err := p.propose("office", lock)
	wantCode(t, err, control.CodeProposalLimit)
	if _, err := p.propose("desk", lock); err != nil {
		t.Fatalf("another station: %v", err)
	}
}

func TestARemovedStationProposesNothingAndItsSuccessorInheritsNothing(t *testing.T) {
	p := startProposing(t, "office")
	old, err := p.propose("office", lock)
	if err != nil {
		t.Fatal(err)
	}
	keys := filepath.Join(p.proposeHome, ".ssh", "authorized_keys")
	write := func(content string) {
		if err := os.WriteFile(keys, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(stationkeys.Invitation{ID: "office", Expires: serviceNow.Add(time.Hour), Key: newBlob(t), Role: control.StationRolePropose}.Line() + "\n")
	_, err = p.propose("office", lock)
	wantCode(t, err, control.CodeNotAllowed)
	key := newBlob(t)
	if _, err := pair(p.env, "office", key); err != nil {
		t.Fatal(err)
	}
	write(proposeKey("office", key).Line() + "\n")
	if got := p.list(t, "office"); len(got) != 0 {
		t.Fatalf("the successor sees %+v", got)
	}
	_, err = p.withdraw("office", old.ID)
	wantCode(t, err, control.CodeNotFound)
	var shown control.ProposalShowResult
	if err := p.as(0, func() error {
		return p.do(control.ProposalShowCommand, control.ProposalIDArgs{ID: old.ID}, &shown)
	}); err != nil || shown.State != control.ProposalOpen || shown.Station != "office" {
		t.Fatalf("root sees %+v, %v", shown, err)
	}
}
