package service_test

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"filippo.io/age"

	"github.com/castrowithcee/qatlas-kit/docker"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/deploylog"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/handover"
	"github.com/castrowithcee/qatlas-host/internal/service"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

const handoverStack = "plain-stack"

// handoverHost is the container engine and the deployer of a host with the stack handoverStack, which runs at first.
type handoverHost struct {
	*fakeDeployer
	*fakeDocker
	mu   sync.Mutex
	dir  string
	down bool
}

type handoverDocker struct {
	*fakeDocker
	h *handoverHost
}

type handoverDeployer struct {
	*fakeDeployer
	h *handoverHost
}

func (h *handoverHost) set(down bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.down = down
}

func (h *handoverHost) runs() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return !h.down
}

func (d handoverDocker) List(context.Context) ([]docker.Container, error) {
	d.h.mu.Lock()
	defer d.h.mu.Unlock()
	c := dbContainer("c-app", handoverStack, "app", "registry.example.test/demo/app:1.0", filepath.Join(d.h.dir, handoverStack))
	if d.h.down {
		c.State = "exited"
	}
	return []docker.Container{c}, nil
}

func (d handoverDeployer) Stop(context.Context, stacks.Stack, *engine.Log) error {
	d.h.set(true)
	return nil
}

func (d handoverDeployer) Start(context.Context, stacks.Stack, *engine.Log) error {
	d.h.set(false)
	return nil
}

// handoverRig is a host that takes part in a handover, with the control station office.
type handoverRig struct {
	*stationRig
	host *handoverHost
}

func startHandover(t *testing.T) *handoverRig {
	t.Helper()
	h := &handoverHost{fakeDeployer: &fakeDeployer{}, fakeDocker: &fakeDocker{}}
	r := &handoverRig{host: h, stationRig: startStations(t, "", func(c *service.Config) {
		c.Docker, c.Deployer = handoverDocker{h.fakeDocker, h}, handoverDeployer{h.fakeDeployer, h}
	})}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.dir = r.dir
	return r
}

func (r *handoverRig) question(question string, args any) (control.StationHandover, error) {
	raw, err := r.ask(exampleStationPropose, control.StationRolePropose, "office", question, args)
	var h control.StationHandover
	if err == nil {
		err = json.Unmarshal(raw, &h)
	}
	return h, err
}

func (r *handoverRig) must(question string, args any, state string) control.StationHandover {
	r.t.Helper()
	h, err := r.question(question, args)
	if err != nil || h.State != state {
		r.t.Fatalf("%s: %+v, %v; want %s", question, h, err, state)
	}
	if _, ok := h.Checked(control.EngineSystem, ""); !ok {
		r.t.Fatalf("%s: the answer does not pass its check: %+v", question, h)
	}
	return h
}

func (r *handoverRig) root(command string, args, result any) {
	r.t.Helper()
	if err := r.call(command, args, result); err != nil {
		r.t.Fatalf("%s: %v", command, err)
	}
}

// info is the one handover of the host as an administrator sees it.
func (r *handoverRig) info() control.HandoverInfo {
	r.t.Helper()
	r.peers.as(exampleAdmin)
	defer r.peers.as(0)
	var list control.HandoverListResult
	r.root(control.HandoverListCommand, nil, &list)
	if len(list.Handovers) != 1 {
		r.t.Fatalf("handovers %+v", list)
	}
	return list.Handovers[0]
}

// approve approves the open proposal of the handover, which must be of kind, and begins the work.
func (r *handoverRig) approve(kind string) (control.HandoverWork, control.HandoverDoneArgs) {
	r.t.Helper()
	info := r.info()
	var shown control.ProposalShowResult
	r.root(control.ProposalShowCommand, control.ProposalIDArgs{ID: info.Proposal}, &shown)
	if shown.Kind != kind || shown.Station != "office" || shown.State != control.ProposalOpen || !strings.Contains(string(shown.Content), info.ID) {
		r.t.Fatalf("proposal %+v", shown)
	}
	r.root(control.ProposalApproveCommand, control.ProposalApproveArgs{ID: shown.ID, Fingerprint: shown.Fingerprint}, nil)
	var work control.HandoverWork
	r.root(control.HandoverBeginCommand, control.HandoverArgs{ID: info.ID, Stack: handoverStack, Proposal: shown.ID}, &work)
	r.root(control.ProposalResultCommand, control.ProposalResultArgs{ID: shown.ID, Fingerprint: shown.Fingerprint, Applied: true}, nil)
	return work, control.HandoverDoneArgs{ID: info.ID, Stack: handoverStack, Outcome: control.HandoverOutcomeDone}
}

func TestAStackIsHandedOverThroughTheChannelOfTheStation(t *testing.T) {
	a, b := startHandover(t), startHandover(t)
	open := b.must(control.StationHandoverOpenCommand, control.StationHandoverOpenArgs{Stack: handoverStack, Engine: "system", SourceName: "old host"}, control.HandoverOpen)
	a.must(control.StationHandoverExportCommand, control.StationHandoverExportArgs{ID: open.ID, Stack: handoverStack, Engine: "system", Recipient: open.Recipient, TargetName: "new host"}, control.HandoverExportProposed)
	if x, y := a.info(), b.info(); x.Fingerprint != y.Fingerprint || !strings.HasPrefix(x.Fingerprint, "SHA256:") || x.Side != control.HandoverSource || y.Side != control.HandoverTarget {
		t.Fatalf("source %+v, target %+v", x, y)
	}

	receipt, data := handover.NewReceipt(), bytes.Repeat([]byte("0123456789abcdef"), control.HandoverPieceBytes/16*3/2)
	work, done := a.approve(control.ProposalKindStackHandoverExport)
	a.root(control.StackStopCommand, control.StackActionArgs{Stack: handoverStack}, nil)
	if err := os.WriteFile(work.File, data, 0o600); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	done.Size, done.SHA256, done.ReceiptSHA256 = int64(len(data)), hex.EncodeToString(sum[:]), handover.ReceiptSum(receipt)
	a.root(control.HandoverDoneCommand, done, nil)

	args := control.StationHandoverArgs{ID: open.ID, Engine: "system"}
	a.must(control.StationHandoverStatusCommand, args, control.HandoverReady)
	carry(t, a, b, open.ID, int64(len(data)))
	b.must(control.StationHandoverImportCommand, args, control.HandoverImportProposed)
	var archive control.HandoverArchive
	b.root(control.HandoverOpenCommand, control.HandoverArgs{ID: open.ID, Stack: handoverStack}, &archive)
	if got, err := os.ReadFile(archive.File); err != nil || !bytes.Equal(got, data) || !strings.HasPrefix(archive.Identity, "AGE-SECRET-KEY-") {
		t.Fatalf("the target has another archive or no key: %v", err)
	}
	_, done = b.approve(control.ProposalKindStackHandoverImport)
	done.Receipt = receipt
	b.root(control.HandoverDoneCommand, done, nil)
	imported := b.must(control.StationHandoverStatusCommand, args, control.HandoverImported)
	a.must(control.StationHandoverRemoveCommand, control.StationHandoverRemoveArgs{ID: open.ID, Engine: "system", Receipt: imported.Receipt}, control.HandoverRemoveProposed)
	_, done = a.approve(control.ProposalKindStackHandoverRemove)
	a.root(control.HandoverDoneCommand, done, nil)
	a.must(control.StationHandoverStatusCommand, args, control.HandoverRemoved)

	a.wantOnePiece(control.StationHandoverReadCommand)
	b.wantOnePiece(control.StationHandoverWriteCommand)
	for _, r := range []*handoverRig{a, b} {
		r.wantHidden(strings.TrimSpace(archive.Identity), receipt, r.state)
		if got := r.proposals("office"); len(got.Proposals) != 0 {
			t.Errorf("the proposals for stacks name a handover: %+v", got)
		}
	}
}

// carry takes the archive of size bytes from a to b, as the control station does.
func carry(t *testing.T, a, b *handoverRig, id string, size int64) {
	t.Helper()
	for at := int64(0); at < size; {
		raw, err := a.ask(exampleStationPropose, control.StationRolePropose, "office", control.StationHandoverReadCommand, control.StationHandoverReadArgs{ID: id, Engine: "system", Offset: at})
		var p control.StationHandoverPiece
		if err != nil || json.Unmarshal(raw, &p) != nil {
			t.Fatalf("read at %d: %v", at, err)
		}
		h, err := b.question(control.StationHandoverWriteCommand, p)
		if err != nil || h.Received != at+int64(len(p.Data)) {
			t.Fatalf("write at %d: %+v, %v", at, h, err)
		}
		at = h.Received
	}
}

// wantOnePiece checks that the action log names the first of the two pieces alone.
func (r *handoverRig) wantOnePiece(command string) {
	r.t.Helper()
	page, err := deploylog.Read(filepath.Join(r.state, deploylog.DirName), deploylog.Query{Limit: 100})
	if err != nil {
		r.t.Fatal(err)
	}
	n := 0
	for _, rec := range page.Records {
		if rec.Entry.Command == command {
			n++
		}
	}
	if n != 1 {
		r.t.Errorf("%s: %d entries", command, n)
	}
}

// wantHidden checks that neither the key nor the receipt is in a log, the list or a proposal, and that no answer to the
// station names the state directory.
func (r *handoverRig) wantHidden(key, receipt, dir string) {
	r.t.Helper()
	seen := r.logs.String()
	raw, _ := json.Marshal(r.info())
	if strings.Contains(string(raw), dir) {
		r.t.Errorf("the list names a path: %s", raw)
	}
	seen += string(raw)
	for _, sub := range []string{"proposals", "audit", "service-log"} {
		files, _ := filepath.Glob(filepath.Join(r.state, sub, "*"))
		if len(files) == 0 {
			r.t.Errorf("no file in %s", sub)
		}
		for _, f := range files {
			data, err := os.ReadFile(f)
			if err != nil {
				r.t.Fatal(err)
			}
			seen += string(data)
		}
	}
	if strings.Contains(seen, key) || strings.Contains(seen, receipt) {
		r.t.Error("the key or the receipt is in a log, a proposal or the list")
	}
}

func exampleRecipient(t *testing.T) string {
	t.Helper()
	key, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatal(err)
	}
	return key.Recipient().String()
}

// exported leaves the host with the archive of a finished export.
func (r *handoverRig) exported() control.StationHandoverArgs {
	r.t.Helper()
	id := "m-" + strings.Repeat("0a", 16)
	a := control.StationHandoverExportArgs{ID: id, Stack: handoverStack, Engine: "system", Recipient: exampleRecipient(r.t), TargetName: "new"}
	r.must(control.StationHandoverExportCommand, a, control.HandoverExportProposed)
	work, done := r.approve(control.ProposalKindStackHandoverExport)
	r.root(control.StackStopCommand, control.StackActionArgs{Stack: handoverStack}, nil)
	if err := os.WriteFile(work.File, []byte("abc"), 0o600); err != nil {
		r.t.Fatal(err)
	}
	sum := sha256.Sum256([]byte("abc"))
	done.Size, done.SHA256, done.ReceiptSHA256 = 3, hex.EncodeToString(sum[:]), handover.ReceiptSum("x")
	r.root(control.HandoverDoneCommand, done, nil)
	return control.StationHandoverArgs{ID: id, Engine: "system"}
}

func TestTheStackRunsAgainAfterTheStationEndedTheHandover(t *testing.T) {
	r := startHandover(t)
	args := r.exported()
	if r.host.runs() {
		t.Fatal("the stack runs while its archive is on the way")
	}
	if _, err := r.question(control.StationHandoverEndCommand, args); err != nil {
		t.Fatal(err)
	}
	for deadline := testwait.Deadline(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if h, err := r.question(control.StationHandoverStatusCommand, args); err == nil && h.State == control.HandoverEnded {
			break
		} else if time.Now().After(deadline) {
			t.Fatalf("%+v, %v", h, err)
		}
	}
	if !r.host.runs() {
		t.Error("the stack does not run")
	}
}

func TestTheSourceStartsTheStackAgainOnlyWithTheProofOfTheTarget(t *testing.T) {
	a, b := startHandover(t), startHandover(t)
	open := b.must(control.StationHandoverOpenCommand, control.StationHandoverOpenArgs{Stack: handoverStack, Engine: "system", SourceName: "old host"}, control.HandoverOpen)
	a.must(control.StationHandoverExportCommand, control.StationHandoverExportArgs{ID: open.ID, Stack: handoverStack, Engine: "system", Recipient: open.Recipient, TargetName: "new host"}, control.HandoverExportProposed)
	work, done := a.approve(control.ProposalKindStackHandoverExport)
	a.root(control.StackStopCommand, control.StackActionArgs{Stack: handoverStack}, nil)
	data := []byte("an archive")
	if err := os.WriteFile(work.File, data, 0o600); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	done.Size, done.SHA256, done.ReceiptSHA256 = int64(len(data)), hex.EncodeToString(sum[:]), handover.ReceiptSum(handover.NewReceipt())
	a.root(control.HandoverDoneCommand, done, nil)
	carry(t, a, b, open.ID, int64(len(data)))
	end := control.StationHandoverEndArgs{ID: open.ID, Engine: "system"}
	if h := b.must(control.StationHandoverImportCommand, end, control.HandoverImportProposed); h.EndProof != "" {
		t.Fatal("the target gives the proof while it may import")
	}
	a.must(control.StationHandoverEndCommand, end, control.HandoverNeedsAdmin)
	if a.host.runs() {
		t.Fatal("the stack runs without the proof of the target")
	}
	b.root(control.ProposalRejectCommand, control.ProposalRejectArgs{ID: b.info().Proposal, Reason: "not now"}, nil)
	ended := b.must(control.StationHandoverEndCommand, end, control.HandoverRejected)
	if ended.EndProof == "" {
		t.Fatal("the target gives no proof of its end")
	}
	end.Proof = ended.EndProof
	a.must(control.StationHandoverEndCommand, end, control.HandoverReturning)
	for deadline := testwait.Deadline(5 * time.Second); a.info().State != control.HandoverEnded; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("%+v", a.info())
		}
	}
	if !a.host.runs() {
		t.Error("the stack does not run")
	}
	for _, r := range []*handoverRig{a, b} {
		r.wantHidden(ended.EndProof, ended.EndProof, r.state)
	}
}

func TestTheHandoversOfARemovedStationEnd(t *testing.T) {
	r := startHandover(t)
	args := r.exported()
	r.writeKeys(control.StationRolePropose, stationLine("branch"))
	_, err := r.ask(exampleStationPropose, control.StationRolePropose, "branch", control.StationHandoverStatusCommand, args)
	wantCode(t, err, control.CodeNotFound)
	r.writeKeys(control.StationRolePropose, stationLine("office"))
	_, err = r.question(control.StationHandoverStatusCommand, args)
	wantCode(t, err, control.CodeNotFound)
	for deadline := testwait.Deadline(5 * time.Second); r.info().State != control.HandoverExpired; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("%+v", r.info())
		}
	}
	if !r.host.runs() {
		t.Error("the stack does not run")
	}
}

func TestNobodyButAStationOfTheRoleProposeReachesAHandover(t *testing.T) {
	r := startHandover(t)
	open := r.must(control.StationHandoverOpenCommand, control.StationHandoverOpenArgs{Stack: handoverStack, Engine: "system", SourceName: "old"}, control.HandoverOpen)
	for _, q := range control.StationHandoverQuestions() {
		_, err := r.ask(exampleStation, control.StationRoleRead, "office", q, control.StationHandoverArgs{ID: open.ID, Engine: "system"})
		wantCode(t, err, control.CodeNotAllowed)
	}
	r.peers.as(exampleAdmin)
	for _, c := range []string{control.HandoverOpenCommand, control.HandoverBeginCommand, control.HandoverDoneCommand} {
		wantCode(t, r.call(c, control.HandoverArgs{ID: open.ID, Stack: handoverStack}, nil), control.CodeNotRoot)
	}
	contents := map[string]any{
		control.ProposalKindStackHandoverExport: control.ProposalHandoverExport{ID: open.ID, Stack: handoverStack, TargetName: "new", Recipient: open.Recipient},
		control.ProposalKindStackHandoverImport: control.ProposalHandoverImport{ID: open.ID, Stack: handoverStack, SourceName: "old", Recipient: open.Recipient, Size: 1, SHA256: strings.Repeat("ab", 32)},
		control.ProposalKindStackHandoverRemove: control.ProposalHandoverRemove{ID: open.ID, Stack: handoverStack, TargetName: "new"},
	}
	for _, kind := range control.HandoverProposalKinds() {
		raw, _ := json.Marshal(contents[kind])
		for _, uid := range []uint32{exampleAdmin, 0} {
			r.peers.as(uid)
			wantCode(t, r.call(control.ProposalSubmitCommand, control.ProposalSubmitArgs{Kind: kind, Content: raw}, nil), control.CodeInvalid)
		}
	}
}

func TestAStationWithdrawsTheProposalOfAHandoverOnlyWithTheHandover(t *testing.T) {
	r := startHandover(t)
	args := control.StationHandoverArgs{ID: "m-" + strings.Repeat("0a", 16), Engine: "system"}
	r.must(control.StationHandoverExportCommand, control.StationHandoverExportArgs{ID: args.ID, Stack: handoverStack, Engine: "system", Recipient: exampleRecipient(t), TargetName: "new"}, control.HandoverExportProposed)
	id := r.info().Proposal
	_, err := r.ask(exampleStationPropose, control.StationRolePropose, "office", control.StationStackWithdrawCommand, control.StationStackWithdrawArgs{ID: id})
	wantCode(t, err, control.CodeNotFound)
	r.root(control.ProposalRejectCommand, control.ProposalRejectArgs{ID: id, Reason: "not now"}, nil)
	r.must(control.StationHandoverStatusCommand, args, control.HandoverRejected)
	_, err = r.question(control.StationHandoverExportCommand, control.StationHandoverExportArgs{ID: "m-" + strings.Repeat("0b", 16), Stack: "nope", Engine: "system", Recipient: exampleRecipient(t), TargetName: "new"})
	wantCode(t, err, control.CodeNoSuchStack)
}

func TestARequestOfAStationIsLargeOnlyForAPiece(t *testing.T) {
	r := startHandover(t)
	r.peers.as(exampleStationPropose)
	for command, code := range map[string]string{control.StationStackProposeCommand: control.CodeTooLarge, control.StationHandoverStatusCommand: control.CodeTooLarge,
		control.StationHandoverWriteCommand: control.CodeBadRequest} {
		conn, err := r.channels[control.StationRolePropose].Dial(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		args, _ := json.Marshal(map[string]string{"stack": strings.Repeat("a", 600<<10)})
		if err := control.WriteFrame(conn, control.StationRequest{V: control.Version, Command: command, Args: args, Station: "office"}, control.MaxResponseBytes); err != nil {
			t.Fatal(err)
		}
		raw, err := control.ReadFrame(bufio.NewReader(conn), control.MaxResponseBytes)
		var resp control.Response
		if err != nil || json.Unmarshal(raw, &resp) != nil || resp.Error == nil || resp.Error.Code != code {
			t.Errorf("%s: %s, %v; want %s", command, raw, err, code)
		}
	}
}
