package cli

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"filippo.io/age"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/handover"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/ownermap"
	"github.com/castrowithcee/qatlas-host/internal/stackarchive"
)

// handoverEnv is the deploy service of one host of a handover: the real states of a handover over stand-ins of its stacks
// and proposals.
type handoverEnv struct {
	t     *testing.T
	m     *handover.Manager
	id    string
	dir   string
	log   bytes.Buffer
	audit []hostchange.AuditEntry

	mu        sync.Mutex
	known, up bool
	mark      time.Time
	starts    int
	proposals map[string]*control.ProposalShowResult
	order     []string
	// hooks run before a command is answered and may answer it.
	hooks    map[string]func() error
	handlers fakeHandlers
}

var stationOffice = handover.Owner{UID: 4301, Station: "office"}

func (e *handoverEnv) Known(string) bool                             { return e.known }
func (e *handoverEnv) Running(context.Context, string) (bool, error) { return e.up, nil }
func (e *handoverEnv) StoppedAt(string) (time.Time, error)           { return e.mark, nil }
func (e *handoverEnv) Stop(context.Context, string) error {
	e.up, e.mark = false, time.Date(2030, 1, 2, 3, 0, 0, 0, time.UTC)
	return nil
}
func (e *handoverEnv) Start(context.Context, string) error {
	e.starts++
	e.up, e.mark = true, time.Time{}
	return nil
}

func (e *handoverEnv) Submit(_ context.Context, by handover.Owner, kind string, content any) (string, error) {
	raw, _ := json.Marshal(content)
	info := proposalInfo(fmt.Sprintf("p-%016x", len(e.proposals)+1), control.ProposalOpen)
	info.Kind, info.Station, info.Fingerprint = kind, by.Station, "fp-"+kind
	e.proposals[info.ID] = &control.ProposalShowResult{ProposalInfo: info, Content: raw}
	return info.ID, nil
}
func (e *handoverEnv) State(id string) (string, error) { return e.proposals[id].State, nil }
func (e *handoverEnv) Close(id string) error {
	if p := e.proposals[id]; p.State == control.ProposalOpen {
		p.State = control.ProposalWithdrawn
	}
	return nil
}

func newHandoverEnv(t *testing.T, handlers fakeHandlers) *handoverEnv {
	t.Helper()
	e := &handoverEnv{t: t, dir: t.TempDir(), known: true, up: true, proposals: map[string]*control.ProposalShowResult{}, hooks: map[string]func() error{}, handlers: handlers}
	e.m = handover.New(handover.Config{StateDir: e.dir, Stacks: e, Proposals: e, Free: func(string) (uint64, error) { return 1 << 50, nil }, Log: slog.New(slog.NewTextHandler(&e.log, nil))})
	oldFor, oldEvery := handoverReportFor, handoverReportEvery
	handoverReportFor, handoverReportEvery = 50*time.Millisecond, time.Millisecond
	t.Cleanup(func() { handoverReportFor, handoverReportEvery = oldFor, oldEvery })

	answer(e, control.ProposalShowCommand, func(a control.ProposalIDArgs) (any, error) { return *e.proposals[a.ID], nil })
	answer(e, control.ProposalApproveCommand, func(a control.ProposalApproveArgs) (any, error) {
		e.proposals[a.ID].State = control.ProposalApproving
		return e.proposals[a.ID].ProposalInfo, nil
	})
	answer(e, control.ProposalResultCommand, func(a control.ProposalResultArgs) (any, error) {
		p := e.proposals[a.ID]
		switch p.Message = a.Message; {
		case a.Applied:
			p.State = control.ProposalApplied
		case a.Retry:
			p.State = control.ProposalOpen
		default:
			p.State = control.ProposalFailed
		}
		return p.ProposalInfo, nil
	})
	answer(e, control.HandoverListCommand, func(a control.HandoverListArgs) (any, error) { return e.m.List(a.ID) })
	answer(e, control.HandoverOpenCommand, func(a control.HandoverArgs) (any, error) { return e.m.Key(a) })
	answer(e, control.HandoverBeginCommand, func(a control.HandoverArgs) (any, error) { return e.m.Begin(context.Background(), a) })
	answer(e, control.HandoverDoneCommand, func(a control.HandoverDoneArgs) (any, error) {
		// The lock must be held until the report is answered.
		if release, err := handover.Hold(filepath.Join(e.dir, handover.DirName, a.ID)); err == nil {
			release()
			t.Errorf("%s was reported without the lock", a.Outcome)
		}
		return e.m.Done(context.Background(), a)
	})
	return e
}

// answer lets the service answer command with do, after its hook.
func answer[A any](e *handoverEnv, command string, do func(A) (any, error)) {
	e.handlers[command] = func(raw json.RawMessage) any {
		e.mu.Lock()
		defer e.mu.Unlock()
		e.order = append(e.order, command)
		var a A
		_ = json.Unmarshal(raw, &a)
		var err error
		if hook := e.hooks[command]; hook != nil {
			err = hook()
		}
		var res any
		if err == nil {
			res, err = do(a)
		}
		if err != nil {
			var ce *control.Error
			if !errors.As(err, &ce) {
				ce = &control.Error{Code: control.CodeInternal, Message: err.Error()}
			}
			return ce
		}
		return res
	}
}

// start serves the handlers and keeps the entries of the action log.
func (e *handoverEnv) start() {
	startFakeService(e.t, e.handlers)
	changeEnv.record = func(a hostchange.AuditEntry) error { e.audit = append(e.audit, a); return nil }
}

// changed are the commands that change something, in order.
func (e *handoverEnv) changed() string {
	var out []string
	for _, c := range e.order {
		if c != control.ProposalShowCommand && c != control.HandoverListCommand && c != control.HandoverOpenCommand {
			out = append(out, c)
		}
	}
	return strings.Join(out, ",")
}

const (
	handoverDone   = "proposal.approve,handover.begin,handover.done,proposal.result"
	noHandoverWork = ""
)

func (e *handoverEnv) info() control.HandoverInfo {
	e.t.Helper()
	l, err := e.m.List(e.id)
	if err != nil {
		e.t.Fatal(err)
	}
	return l.Handovers[0]
}

func (e *handoverEnv) proposal() *control.ProposalShowResult { return e.proposals[e.info().Proposal] }

func (e *handoverEnv) want(state, proposal, changed string) {
	e.t.Helper()
	if h := e.info(); h.State != state || e.proposal().State != proposal || e.changed() != changed {
		e.t.Errorf("handover %s (%s), proposal %s (%s), calls %s; want %s, %s, %s", h.State, h.Note, e.proposal().State, e.proposal().Message, e.changed(), state, proposal, changed)
	}
}

// approve runs the approval with the answers of a person at the terminal.
func (e *handoverEnv) approve(answers string, args ...string) (int, string, string) {
	e.t.Helper()
	useTerminalStdin(e.t, answers)
	return run(e.t, append([]string{"proposal", "approve", e.info().Proposal, "--output", "json"}, args...)...)
}

// secret fails when one of the values is in the output, the journal, the action log or what the service shows and logs.
func (e *handoverEnv) secret(output string, values ...string) {
	e.t.Helper()
	list, _ := e.m.List("")
	seen := output + e.log.String() + fmt.Sprintf("%+v %+v %+v", e.audit, list, e.proposal().ProposalInfo)
	files, _ := filepath.Glob(filepath.Join(changeEnv.journalDir, "*"))
	for _, f := range files {
		data, _ := os.ReadFile(f)
		seen += string(data)
	}
	for _, v := range values {
		if v == "" || strings.Contains(seen, v) {
			e.t.Errorf("a secret is shown, kept or empty (%d characters)", len(v))
		}
	}
}

// effectOfRun is the effect fingerprint that a run without --confirm prints.
func effectOfRun(t *testing.T, stderr string) string {
	t.Helper()
	_, after, ok := strings.Cut(stderr, "Effect fingerprint: ")
	if !ok {
		t.Fatalf("no effect fingerprint in %q", stderr)
	}
	return strings.TrimSpace(strings.SplitN(after, "\n", 2)[0])
}

// sourceEnv is the old host: the stack shop in a source, exported by the real action.
type sourceEnv struct {
	*handoverEnv
	key   *age.X25519Identity
	check control.StackMoveCheckResult
	// fail ends the export after the stack stopped.
	fail error
	// during runs while the stack stands still.
	during func()
}

func newSourceEnv(t *testing.T) *sourceEnv {
	t.Helper()
	useRegularBackupActions(t)
	useFolderHost(t)
	key, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatal(err)
	}
	e := &sourceEnv{handoverEnv: newHandoverEnv(t, fakeHandlers{}), key: key, check: control.StackMoveCheckResult{Stack: "shop", Engine: "system",
		Warnings: []control.StackMoveIssue{{Code: "webhook", Reason: "a webhook calls this stack", Fix: "Add a new one."}}}}
	src := t.TempDir()
	if err := errors.Join(os.Mkdir(filepath.Join(src, "shop"), 0o755), os.WriteFile(filepath.Join(src, "shop", "compose.yaml"), []byte(importCompose), 0o644)); err != nil {
		t.Fatal(err)
	}
	answer(e.handoverEnv, control.StackMoveCheckCommand, func(control.StackMoveCheckArgs) (any, error) { return e.check, nil })
	e.hooks[control.StackMoveCheckCommand] = func() error { e.order = e.order[:len(e.order)-1]; return nil }
	oldPrepare, oldFinish := prepareExport, finishExport
	t.Cleanup(func() { prepareExport, finishExport = oldPrepare, oldFinish })
	prepareExport = func(ctx context.Context, r hostchange.StackExportRequest, checkOnly bool) (control.StackExportParts, error) {
		res := control.StackExportParts{Check: e.check, Running: e.up, Source: src, Folder: "shop", Commit: "c0ffee", DumpDir: hostchange.DeployExportDir + "/shop"}
		if r.Recipient != key.Recipient().String() {
			t.Errorf("recipient %q", r.Recipient)
		}
		if checkOnly {
			return res, nil
		}
		_ = e.Stop(ctx, "shop")
		if e.during != nil {
			e.during()
		}
		return res, nil
	}
	finishExport = func(ctx context.Context, a control.StackExportFinishArgs) error {
		if a.Start {
			e.up, e.mark = true, time.Time{}
			return nil
		}
		return e.fail
	}
	changeEnv.registry, changeEnv.exec = hostchange.Default, hostchange.SystemExecutor{}
	e.id = "m-" + randomHexText(16)
	if _, err := e.m.Export(context.Background(), stationOffice, control.StationHandoverExportArgs{ID: e.id, Stack: "shop", Recipient: key.Recipient().String(), TargetName: "new-host"}); err != nil {
		t.Fatal(err)
	}
	e.start()
	return e
}

// interruptHandover returns what interrupts the approval that runs, as a signal does.
func interruptHandover(t *testing.T) func() {
	t.Helper()
	old := handoverInterrupt
	t.Cleanup(func() { handoverInterrupt = old })
	var interrupt context.CancelFunc
	handoverInterrupt = func(ctx context.Context) (context.Context, context.CancelFunc) {
		ctx, interrupt = context.WithCancel(ctx)
		return ctx, interrupt
	}
	return func() { interrupt() }
}

func randomHexText(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (e *sourceEnv) archive() []byte {
	data, _ := os.ReadFile(filepath.Join(e.dir, handover.DirName, e.id, handover.ArchiveFile))
	return data
}

func TestApprovingTheExportOfAHandoverWritesTheArchiveForTheTargetOnly(t *testing.T) {
	e := newSourceEnv(t)
	code, out, errOut := e.approve("y\n")
	if code != 0 {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out, errOut)
	}
	e.want(control.HandoverReady, control.ProposalApplied, handoverDone)
	if e.up {
		t.Error("the stack runs while the archive is on its way")
	}
	m, err := stackarchive.DecryptWith(io.Discard, bytes.NewReader(e.archive()), e.key.String())
	if err != nil || m.Stack != "shop" || !m.Stopped || m.Receipt == "" {
		t.Fatalf("manifest of %s, %v", m.Stack, err)
	}
	sum := sha256.Sum256(e.archive())
	res := decode(t, out)
	if res["sha256"] != hex.EncodeToString(sum[:]) || e.info().SHA256 != res["sha256"] || res["state"] != control.HandoverReady || res["handover"] != e.id {
		t.Errorf("result %v, handover %+v", res, e.info())
	}
	mustContain(t, errOut, "new-host", "station:  office", control.HandoverFingerprint(e.key.Recipient().String()), "a webhook calls this stack", "It stays stopped until it", "qhost stack handover list")
	e.secret(out+errOut, m.Receipt, e.key.String())
	if len(e.audit) != 1 || e.audit[0].Action != hostchange.ActionStackExport || e.audit[0].Result != hostchange.ResultApplied {
		t.Errorf("action log = %+v", e.audit)
	}
	e.removable(m.Receipt)
}

// removable fails when the source does not take the receipt for the archive it gave out.
func (e *sourceEnv) removable(receipt string) {
	e.t.Helper()
	for at := int64(0); at < int64(len(e.archive())); at += control.HandoverPieceBytes {
		if _, err := e.m.Read(stationOffice, control.StationHandoverReadArgs{ID: e.id, Offset: at}); err != nil {
			e.t.Fatal(err)
		}
	}
	if _, err := e.m.Remove(context.Background(), stationOffice, control.StationHandoverRemoveArgs{ID: e.id, Receipt: receipt}); err != nil {
		e.t.Errorf("the receipt: %v", err)
	}
}

func TestTheExportOfAHandoverThatFailsStartsTheStackAgainAndEndsIt(t *testing.T) {
	for name, tc := range map[string]struct {
		change func(e *sourceEnv)
		text   string
	}{
		"the export fails": {func(e *sourceEnv) { e.fail = errors.New("the files changed") }, "the files changed"},
		"it is interrupted": {func(e *sourceEnv) {
			e.during = interruptHandover(t)
		}, "interrupted"},
	} {
		e := newSourceEnv(t)
		tc.change(e)
		code, out, errOut := e.approve("y\n")
		if code == 0 || out != "" || !strings.Contains(errOut, tc.text) || !strings.Contains(errOut, "was started again") {
			t.Errorf("%s: code %d, stdout %q, stderr %q", name, code, out, errOut)
		}
		e.m.Sweep(context.Background())
		e.want(control.HandoverFailed, control.ProposalFailed, handoverDone)
		if !e.up || e.starts != 0 || len(e.archive()) != 0 {
			t.Errorf("%s: up %v, %d more starts, %d bytes are left", name, e.up, e.starts, len(e.archive()))
		}
	}
}

func TestAnExportOfAHandoverTheServiceDoesNotTakeGivesTheStackBack(t *testing.T) {
	// Somebody started the stack while the archive was written.
	e := newSourceEnv(t)
	e.hooks[control.HandoverDoneCommand] = func() error { e.hooks[control.HandoverDoneCommand] = nil; return e.Start(context.Background(), "shop") }
	code, _, errOut := e.approve("y\n")
	e.m.Sweep(context.Background())
	if code == 0 || !strings.Contains(errOut, "does not take the archive") || e.starts != 1 || !e.up {
		t.Errorf("started: code %d, %d starts, stderr %q", code, e.starts, errOut)
	}
	e.want(control.HandoverFailed, control.ProposalFailed, "proposal.approve,handover.begin,handover.done,handover.done,proposal.result")

	// The station ended the handover meanwhile.
	e = newSourceEnv(t)
	e.during = func() { _, _ = e.m.End(stationOffice, control.StationHandoverEndArgs{ID: e.id}) }
	code, out, errOut := e.approve("y\n")
	if code != 0 || decode(t, out)["state"] != control.HandoverReturning || !strings.Contains(errOut, "ended the handover meanwhile") {
		t.Errorf("ended: code %d, stdout %q, stderr %q", code, out, errOut)
	}
	e.m.Sweep(context.Background())
	e.want(control.HandoverEnded, control.ProposalApplied, handoverDone)
	if !e.up {
		t.Error("the stack does not run again")
	}
}

func TestAnExportOfAHandoverNobodyCouldReportSaysWhatHappens(t *testing.T) {
	e := newSourceEnv(t)
	e.handlers[control.HandoverDoneCommand] = nil
	delete(e.handlers, control.HandoverDoneCommand)
	code, out, errOut := e.approve("y\n")
	if code == 0 || out != "" || !strings.Contains(errOut, "could not be told") || !strings.Contains(errOut, "starts the stack again") || e.info().State != control.HandoverExporting {
		t.Errorf("code %d, stdout %q, stderr %q, state %s", code, out, errOut, e.info().State)
	}
	if release, err := handover.Hold(filepath.Join(e.dir, handover.DirName, e.id)); err != nil {
		t.Errorf("the lock is still held: %v", err)
	} else {
		release()
	}
}

func TestTheApprovalOfAnExportChangesNothingWithoutAPersonsYes(t *testing.T) {
	e := newSourceEnv(t)
	code, _, errOut := e.approve("n\n")
	if code == 0 || !strings.Contains(errOut, "confirmation-declined") {
		t.Errorf("declined: code %d, stderr %q", code, errOut)
	}
	if code, _, errOut := e.approve("y\n", "--agent"); code == 0 || !strings.Contains(errOut, "not for an agent") {
		t.Errorf("an agent: code %d, stderr %q", code, errOut)
	}
	if code, _, errOut := e.approve("y\n", "--folder", "/srv/x"); code != 2 || !strings.Contains(errOut, control.ProposalKindStackHandoverImport) {
		t.Errorf("an option of the import: code %d, stderr %q", code, errOut)
	}
	// What blocks is shown, and the proposal stays open.
	e.check.Blocks = []control.StackMoveIssue{{Code: "outside-bind-mount", Reason: "a bind mount leads outside", Fix: "Move it."}}
	if code, _, errOut := e.approve("y\n"); code == 0 || !strings.Contains(errOut, "a bind mount leads outside") || strings.Contains(errOut, "[y/N]") {
		t.Errorf("a block: code %d, stderr %q", code, errOut)
	}
	e.check.Blocks = nil
	// The state changes between the question and the last look.
	shown := 0
	e.hooks[control.StackMoveCheckCommand] = func() error {
		e.order = e.order[:len(e.order)-1]
		if shown++; shown == 2 {
			e.check.Warnings = nil
		}
		return nil
	}
	if code, _, errOut := e.approve("y\n"); code == 0 || !strings.Contains(errOut, "state-changed") || !strings.Contains(errOut, "It is now:") {
		t.Errorf("another effect: code %d, stderr %q", code, errOut)
	}
	e.want(control.HandoverExportProposed, control.ProposalOpen, noHandoverWork)
	if !e.up {
		t.Error("the stack was stopped")
	}
}

func TestAReviewedHandoverNeedsTheEffectThatWasShown(t *testing.T) {
	e := newSourceEnv(t)
	bound := []string{"--fingerprint", e.proposal().Fingerprint}
	code, _, errOut := e.approve("", bound...)
	effect := effectOfRun(t, errOut)
	if code != 2 {
		t.Errorf("without --confirm: code %d", code)
	}
	if code, _, errOut := e.approve("", append(bound, "--confirm")...); code != 2 || !strings.Contains(errOut, "--expect-effect") {
		t.Errorf("without the effect: code %d, stderr %q", code, errOut)
	}
	if code, _, errOut := e.approve("", append(bound, "--confirm", "--expect-effect", "sha256:other")...); code == 0 || !strings.Contains(errOut, "state-changed") {
		t.Errorf("another effect: code %d, stderr %q", code, errOut)
	}
	if code, _, errOut := e.approve("", "--fingerprint", "fp-other", "--confirm", "--expect-effect", effect); code == 0 || !strings.Contains(errOut, "not the one that was shown") {
		t.Errorf("another proposal: code %d, stderr %q", code, errOut)
	}
	e.want(control.HandoverExportProposed, control.ProposalOpen, noHandoverWork)
	if code, _, errOut := e.approve("", append(bound, "--confirm", "--expect-effect", effect)...); code != 0 {
		t.Errorf("code %d, stderr %q", code, errOut)
	}
	e.want(control.HandoverReady, control.ProposalApplied, handoverDone)
}

func TestShowingTheProposalOfAHandoverNamesTheKeyToCompare(t *testing.T) {
	e := newSourceEnv(t)
	code, out, errOut := run(t, "proposal", "show", e.info().Proposal, "--output", "json")
	if code != 0 || decode(t, out)["key_fingerprint"] != e.info().Fingerprint || decode(t, out)["station"] != "office" {
		t.Errorf("code %d, stdout %q, stderr %q", code, out, errOut)
	}
}

// handoverArchive is testArchive for the key of a handover.
func handoverArchive(t *testing.T, recipient, stack, receipt string) []byte {
	t.Helper()
	return sealedArchive(t, recipient, 0, stackarchive.Manifest{Format: 1, Version: "1.2.3", Created: time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC), Stack: stack, Project: stack, Engine: "system",
		Architecture: "linux/amd64", Stopped: true, Versioned: []string{"compose.yaml"}, Folders: []string{}, Volumes: []stackarchive.Volume{{Key: "db", Name: stack + "_db"}}, Receipt: receipt,
		Routes: []stackarchive.Route{{Domain: "shop.example.test", Service: "db", Port: 5432, Cert: "acme"}}})
}

// sealedArchive is an archive with the manifest m whose files belong to uid.
func sealedArchive(t *testing.T, recipient string, uid int, m stackarchive.Manifest) []byte {
	t.Helper()
	manifest, _ := json.Marshal(m)
	to, err := age.ParseX25519Recipient(recipient)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	enc, err := age.Encrypt(&out, to)
	if err != nil {
		t.Fatal(err)
	}
	tw := tar.NewWriter(enc)
	for _, f := range [][2]string{{"manifest.json", string(manifest)}, {"stack/", ""}, {"stack/compose.yaml", importCompose}, {"volumes/db/", ""}, {"volumes/db/f", "v"}} {
		h := &tar.Header{Name: f[0], Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(f[1])), Uid: uid, Gid: uid}
		if strings.HasSuffix(f[0], "/") {
			h.Typeflag, h.Mode = tar.TypeDir, 0o755
		}
		err = errors.Join(err, tw.WriteHeader(h))
		_, werr := tw.Write([]byte(f[1]))
		err = errors.Join(err, werr)
	}
	if err := errors.Join(err, tw.Close(), enc.Close()); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// execFunc runs the commands of the stand-in of an action.
type execFunc func(ctx context.Context) error

func (f execFunc) Run(ctx context.Context, _ hostchange.Command) ([]byte, error) { return nil, f(ctx) }

// targetEnv is the new host: the archive of the stack has arrived, and the action stack.import only notes what it gets.
type targetEnv struct {
	*handoverEnv
	f       *importFixture
	receipt string
	stacks  []control.StackInfo
}

func newTargetEnv(t *testing.T, stack string) *targetEnv {
	t.Helper()
	return newTargetEnvWith(t, func(recipient, receipt string) []byte { return handoverArchive(t, recipient, stack, receipt) })
}

func newTargetEnvWith(t *testing.T, archive func(recipient, receipt string) []byte) *targetEnv {
	t.Helper()
	f := newImportFixture(t)
	e := &targetEnv{handoverEnv: newHandoverEnv(t, f.handlers), f: f, receipt: handover.NewReceipt()}
	e.known, e.up = false, false
	h, err := e.m.Open(stationOffice, control.StationHandoverOpenArgs{Stack: "shop", SourceName: "old-host"})
	if err != nil {
		t.Fatal(err)
	}
	e.id = h.ID
	data := archive(h.Recipient, e.receipt)
	sum := sha256.Sum256(data)
	if _, err := e.m.Write(stationOffice, control.StationHandoverPiece{ID: h.ID, Size: int64(len(data)), SHA256: hex.EncodeToString(sum[:]), Data: data}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.m.Import(context.Background(), stationOffice, h.ID); err != nil {
		t.Fatal(err)
	}
	f.handlers[control.StacksListCommand] = func(json.RawMessage) any { return control.StacksResult{Stacks: e.stacks} }
	e.start()
	changeEnv.exec = execFunc(func(context.Context) error { e.known = true; return nil })
	return e
}

func (e *targetEnv) identity() string {
	data, _ := os.ReadFile(filepath.Join(e.dir, handover.DirName, e.id, "identity"))
	return strings.TrimSpace(string(data))
}

func TestApprovingTheImportOfAHandoverShowsThePreviewAndProvesTheFirstRun(t *testing.T) {
	e := newTargetEnv(t, "shop")
	key := e.identity()
	code, out, errOut := e.approve("y\n", "--folder", e.f.folder)
	if code != 0 {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out, errOut)
	}
	e.want(control.HandoverImported, control.ProposalApplied, handoverDone)
	h := e.info()
	if want := []string{filepath.Join(e.dir, handover.DirName, e.id, handover.ArchiveFile), e.f.folder, h.SHA256, hostchange.StackImportHandover}; !slices.Equal(e.f.args, want) {
		t.Errorf("args %q, want %q", e.f.args, want)
	}
	var in hostchange.StackImportInput
	if err := json.Unmarshal(e.f.input, &in); err != nil || in.Identity != key || in.Passphrase != "" {
		t.Errorf("input: %v", err)
	}
	mustContain(t, errOut, "old-host", h.Fingerprint, "SHA-256 "+h.SHA256, "WHAT THE STACK MAY DO", "!! db: privileged true", "route shop.example.test to db", "volume shop_db", "postgres:16: in its registry")
	if res := decode(t, out); res["state"] != control.HandoverImported || res["folder"] != e.f.folder || res["engine"] != "system" {
		t.Errorf("result %v", res)
	}
	e.secret(out+errOut, e.receipt, key)
	if st, err := e.m.Status(stationOffice, e.id); err != nil || st.Receipt != e.receipt {
		t.Errorf("the station gets no receipt: %v", err)
	}
	if e.identity() != "" {
		t.Error("the private key is still there")
	}
}

func TestTheImportOfAHandoverThatFailsEndsItAndLetsTheSourceStart(t *testing.T) {
	for name, do := range map[string]func(context.Context) error{
		"a step fails": func(context.Context) error { return errors.New("the first run failed") },
		"it is interrupted": func(ctx context.Context) error {
			_ = syscall.Kill(os.Getpid(), syscall.SIGTERM)
			<-ctx.Done()
			return errors.New("the import was interrupted")
		},
	} {
		e := newTargetEnv(t, "shop")
		key := e.identity()
		changeEnv.exec = execFunc(do)
		code, out, errOut := e.approve("y\n", "--folder", e.f.folder)
		if code == 0 || out != "" || !strings.Contains(errOut, "failed and the handover ends") {
			t.Errorf("%s: code %d, stdout %q, stderr %q", name, code, out, errOut)
		}
		e.want(control.HandoverFailed, control.ProposalFailed, handoverDone)
		e.secret(out+errOut, e.receipt, key)
		if e.identity() != "" {
			t.Errorf("%s: the private key is still there", name)
		}
	}
}

func TestAnImportThatCouldNotBeTakenBackIsNotReportedAsGone(t *testing.T) {
	e := newTargetEnv(t, "shop")
	changeEnv.exec = execFunc(func(ctx context.Context) error {
		hostchange.StackHandoverOf(ctx).Stuck = true
		return errors.New("the service did not remove the stack")
	})
	code, _, errOut := e.approve("y\n", "--folder", e.f.folder)
	if code == 0 || !strings.Contains(errOut, "stack handover resolve "+e.id+" --outcome failed") {
		t.Errorf("code %d, stderr %q", code, errOut)
	}
	e.want(control.HandoverImporting, control.ProposalFailed, "proposal.approve,handover.begin,proposal.result")
}

func TestAnImportNobodyCouldReportIsResolvedByAnAdministrator(t *testing.T) {
	e := newTargetEnv(t, "shop")
	e.hooks[control.HandoverDoneCommand] = func() error { return errors.New("no disk") }
	code, _, errOut := e.approve("y\n", "--folder", e.f.folder)
	if code == 0 || !strings.Contains(errOut, "the stack stays on this host") || !strings.Contains(errOut, "--outcome imported") {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	delete(e.hooks, control.HandoverDoneCommand)
	type try struct {
		outcome, text string
		code          int
		stacks        []control.StackInfo
		extra         []string
	}
	yes, here := []string{"--confirm", "--yes"}, []control.StackInfo{{Name: "shop"}}
	resolve := func(c try) string {
		t.Helper()
		e.stacks = c.stacks
		code, out, errOut := run(t, append([]string{"stack", "handover", "resolve", e.id, "--output", "json", "--outcome", c.outcome}, c.extra...)...)
		if code != c.code || !strings.Contains(errOut, c.text) {
			t.Errorf("%+v: code %d, stderr %q", c, code, errOut)
		}
		return out
	}
	for _, c := range []try{
		{"imported", "is not set up on this host", 2, nil, yes},
		{"", "--outcome must be", 2, nil, yes},
		{"failed", "a person decides", 1, nil, append([]string{"--agent"}, yes...)},
		{"imported", "is stopped", 2, []control.StackInfo{{Name: "shop", Stopped: &control.HoldInfo{}}}, yes},
		{"failed", "could run on both hosts", 2, here, yes},
		{"imported", "", 2, here, nil},
	} {
		resolve(c)
	}
	if e.info().State != control.HandoverImporting {
		t.Fatalf("state %s", e.info().State)
	}
	if out := resolve(try{"imported", "never starts it again", 0, here, yes}); decode(t, out)["state"] != control.HandoverImported {
		t.Errorf("stdout %q", out)
	}
	if st, err := e.m.Status(stationOffice, e.id); err != nil || st.Receipt != e.receipt {
		t.Errorf("the station gets no receipt: %v", err)
	}
	resolve(try{"imported", "needs no administrator", 2, here, yes})
}

func TestAnImportThatStillWorksIsNotResolved(t *testing.T) {
	e := newTargetEnv(t, "shop")
	e.known, e.stacks = true, []control.StackInfo{{Name: "shop"}}
	changeEnv.exec = execFunc(func(context.Context) error {
		if code, _, errOut := run(t, "stack", "handover", "resolve", e.id, "--outcome", "imported", "--confirm", "--yes"); code == 0 || !strings.Contains(errOut, "still works") {
			t.Errorf("code %d, stderr %q", code, errOut)
		}
		return nil
	})
	if code, _, errOut := e.approve("y\n", "--folder", e.f.folder); code != 0 {
		t.Errorf("code %d, stderr %q", code, errOut)
	}
}

func TestAnImportThatDidNotBeginLeavesTheProposalOpen(t *testing.T) {
	for name, change := range map[string]func(e *targetEnv){
		"interrupted before": func(e *targetEnv) {
			interrupt := interruptHandover(t)
			e.hooks[control.HandoverBeginCommand] = func() error { interrupt(); return nil }
		},
		"the journal is locked": func(*targetEnv) { changeEnv.journalDir = "/proc/none" },
	} {
		e := newTargetEnv(t, "shop")
		change(e)
		if code, _, errOut := e.approve("y\n", "--folder", e.f.folder); code == 0 || e.f.args != nil {
			t.Errorf("%s: code %d, args %q, stderr %q", name, code, e.f.args, errOut)
		}
		e.want(control.HandoverImportProposed, control.ProposalOpen, handoverDone)
		if e.identity() == "" {
			t.Errorf("%s: the private key is gone", name)
		}
	}
}

func TestOnlyTheArchiveOfTheHandoverIsImported(t *testing.T) {
	for name, tc := range map[string]struct {
		stack  string
		change func(e *targetEnv)
		text   string
	}{
		"another stack": {"blog", func(*targetEnv) {}, "it holds the stack blog, not the stack shop"},
		"a changed archive": {"shop", func(e *targetEnv) {
			e.write(handoverArchive(e.t, e.recipient(), "shop", handover.NewReceipt()))
		}, "its checksum is"},
		"another key": {"shop", func(e *targetEnv) {
			key, _ := age.GenerateX25519Identity()
			e.write(handoverArchive(e.t, key.Recipient().String(), "shop", handover.NewReceipt()))
		}, "does not open the archive"},
		"a link": {"shop", func(e *targetEnv) {
			file := filepath.Join(e.dir, handover.DirName, e.id, handover.ArchiveFile)
			if err := errors.Join(os.Rename(file, file+".x"), os.Symlink(file+".x", file)); err != nil {
				e.t.Fatal(err)
			}
		}, "cannot be imported"},
	} {
		e := newTargetEnv(t, tc.stack)
		key := e.identity()
		tc.change(e)
		code, out, errOut := e.approve("y\n", "--folder", e.f.folder)
		if code == 0 || e.f.args != nil || !strings.Contains(errOut, tc.text) || strings.Contains(errOut, "[y/N]") {
			t.Errorf("%s: code %d, args %q, stderr %q", name, code, e.f.args, errOut)
		}
		e.secret(out+errOut, key)
		e.want(control.HandoverImportProposed, control.ProposalOpen, noHandoverWork)
	}
}

func (e *targetEnv) recipient() string {
	key, err := age.ParseX25519Identity(e.identity())
	if err != nil {
		e.t.Fatal(err)
	}
	return key.Recipient().String()
}

func (e *targetEnv) write(data []byte) {
	if err := os.WriteFile(filepath.Join(e.dir, handover.DirName, e.id, handover.ArchiveFile), data, 0o600); err != nil {
		e.t.Fatal(err)
	}
}

func TestTheImportOfAHandoverIsBoundToThePreviewThatWasShown(t *testing.T) {
	e := newTargetEnv(t, "shop")
	// The archive is swapped between the question and the last look.
	opened := 0
	e.hooks[control.HandoverOpenCommand] = func() error {
		if opened++; opened == 2 {
			e.write(handoverArchive(t, e.recipient(), "shop", handover.NewReceipt()))
		}
		return nil
	}
	if code, _, errOut := e.approve("y\n", "--folder", e.f.folder); code == 0 || e.f.args != nil || !strings.Contains(errOut, "its checksum is") {
		t.Errorf("a swapped archive: code %d, stderr %q", code, errOut)
	}
	e = newTargetEnv(t, "shop")
	// The folder comes up between the question and the last look.
	opened = 0
	e.hooks[control.HandoverOpenCommand] = func() error {
		if opened++; opened == 2 {
			return os.Mkdir(e.f.folder, 0o755)
		}
		return nil
	}
	if code, _, errOut := e.approve("y\n", "--folder", e.f.folder); code == 0 || e.f.args != nil || !strings.Contains(errOut, "state-changed") || !strings.Contains(errOut, "exists already") {
		t.Errorf("a folder that came up: code %d, stderr %q", code, errOut)
	}
	// It is a block from now on, and another place can be chosen.
	if code, _, errOut := e.approve("y\n", "--folder", e.f.folder); code == 0 || e.f.args != nil || !strings.Contains(errOut, "THE IMPORT IS NOT POSSIBLE") || strings.Contains(errOut, "[y/N]") {
		t.Errorf("a block: code %d, stderr %q", code, errOut)
	}
	if code, _, errOut := e.approve("y\n", "--folder", "/srv/x", "--into", "src-a"); code != 2 {
		t.Errorf("two places: code %d, stderr %q", code, errOut)
	}
	e.want(control.HandoverImportProposed, control.ProposalOpen, noHandoverWork)
}

func TestTheExportOfAHandoverReachesTheRootlessEngineOfItsProposal(t *testing.T) {
	e := newSourceEnv(t)
	d := useFolderHost(t)
	eps := engineHost(t, d, "alice")
	e.start()
	useEngineAccounts(t)
	e.handlers[control.BackupEngineCommand] = rootlessAnswer(t, aliceIDs, "/home/alice")
	serveFake(t, eps["alice"], e.handlers)
	var args []string
	reg := hostchange.NewRegistry()
	if err := reg.Register(hostchange.Definition{ID: hostchange.ActionStackExport, WantsSecret: true, Plan: func(a []string, _ []byte) (hostchange.Plan, error) {
		args = a
		return hostchange.Plan{Sentence: "Export.", NotReversible: "demo", Commands: []hostchange.Command{{Argv: []string{"demo"}}}}, nil
	}}); err != nil {
		t.Fatal(err)
	}
	changeEnv.registry, changeEnv.exec = func() *hostchange.Registry { return reg }, execFunc(func(context.Context) error { return errors.New("demo") })
	inner := prepareExport
	prepareExport = func(ctx context.Context, r hostchange.StackExportRequest, checkOnly bool) (control.StackExportParts, error) {
		if r.Engine != "rootless:alice" || r.Rootless == nil {
			t.Errorf("request %+v", r)
		}
		parts, err := inner(ctx, r, checkOnly)
		// The files of the test belong to no range of the engine.
		parts.Source, parts.Folder = filepath.Join(t.TempDir(), "none"), ""
		return parts, err
	}
	code, _, errOut := e.approve("y\n", "--engine", "rootless:alice")
	if code == 0 || args != nil || !strings.Contains(errOut, "cannot be exported") {
		t.Errorf("a folder that is not of the engine: code %d, args %q, stderr %q", code, args, errOut)
	}
	e.want(control.HandoverExportProposed, control.ProposalOpen, noHandoverWork)
}

func TestTheStackOfARootlessEngineGoesIntoTheEngineOfItsHandover(t *testing.T) {
	ids := engineMap(t, "0:1000:1,1:100000:65536")
	e := newTargetEnvWith(t, func(recipient, receipt string) []byte {
		return sealedArchive(t, recipient, 100999, stackarchive.Manifest{Format: 1, Stack: "shop", Project: "shop", Engine: "rootless:carol", IDs: &ownermap.Namespace{UID: ids, GID: ids}, Receipt: receipt,
			Architecture: "linux/amd64", Stopped: true, Volumes: []stackarchive.Volume{{Key: "db", Name: "shop_db"}}})
	})
	eps := engineHost(t, useFolderHost(t), "alice", "bob")
	useEngineAccounts(t)
	e.handlers[control.BackupEngineCommand] = rootlessAnswer(t, aliceIDs, "/home/alice")
	serveFake(t, eps["alice"], e.handlers)
	code, out, errOut := e.approve("y\n", "--folder", e.f.folder, "--engine", "rootless:alice")
	if code != 0 || decode(t, out)["engine"] != "rootless:alice" {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out, errOut)
	}
	if len(e.f.args) != 5 || e.f.args[3] != "engine=rootless:alice" || e.f.args[4] != hostchange.StackImportHandover {
		t.Errorf("args %q", e.f.args)
	}
	e.want(control.HandoverImported, control.ProposalApplied, handoverDone)
}

func TestTheRemovalOfAHandoverIsTheRemovalByHand(t *testing.T) {
	for _, tc := range []struct {
		name, answers string
		args          []string
		state         string
		proposal      string
		change        func(e *removalEnv)
		code          int
		text          string
	}{
		{name: "at a terminal", answers: "shop\ny\nn\n", state: control.HandoverRemoved, proposal: control.ProposalApplied, text: "Close port 8080/tcp"},
		{name: "the name is not typed", answers: "y\n", state: control.HandoverRemoveProposed, proposal: control.ProposalOpen, code: 2, text: "the name was not repeated"},
		{name: "not all is done", answers: "shop\nn\nn\n", state: control.HandoverKept, proposal: control.ProposalFailed, code: 1, text: "not completely removed",
			change: func(e *removalEnv) { e.r.fail[hostchange.ActionRouteRemove] = errors.New("the list is locked") }},
		{name: "the service refuses", answers: "shop\nn\nn\n", state: control.HandoverRemoveProposed, proposal: control.ProposalOpen, code: 1, text: "could not be pushed",
			change: func(e *removalEnv) {
				e.r.results = []any{control.NewError(control.CodePushRejected, "the commit could not be pushed")}
			}},
		{name: "the stack was started", answers: "shop\nn\nn\n", state: control.HandoverRemoveProposed, proposal: control.ProposalFailed, code: 1, text: "started",
			change: func(e *removalEnv) {
				e.hooks[control.HandoverBeginCommand] = func() error { return e.Start(context.Background(), "shop") }
			}},
		{name: "a block", answers: "shop\n", state: control.HandoverRemoveProposed, proposal: control.ProposalOpen, code: 1, text: "something is mounted",
			change: func(e *removalEnv) {
				p := shopPlan()
				p.Blocked = []string{"something is mounted in the folder"}
				e.r.plans = []control.StackRemovePlan{p}
			}},
		{name: "another plan at the last look", answers: "shop\nn\nn\n", state: control.HandoverRemoveProposed, proposal: control.ProposalOpen, code: 1, text: "state-changed",
			change: func(e *removalEnv) {
				p := shopPlan()
				p.Volumes = append(p.Volumes, "shop_new")
				e.r.plans = []control.StackRemovePlan{shopPlan(), p}
			}},
	} {
		e := newRemovalEnv(t)
		if tc.change != nil {
			tc.change(e)
		}
		code, out, errOut := e.approve(tc.answers, tc.args...)
		if code != tc.code || !strings.Contains(errOut, tc.text) || !strings.Contains(errOut, "shop.example.org") {
			t.Errorf("%s: code %d, stdout %q, stderr %q", tc.name, code, out, errOut)
		}
		if h := e.info(); h.State != tc.state || e.proposal().State != tc.proposal {
			t.Errorf("%s: handover %s (%s), proposal %s, want %s and %s", tc.name, h.State, h.Note, e.proposal().State, tc.state, tc.proposal)
		}
		if worked := len(e.r.order) > 0; worked != (tc.state == control.HandoverRemoved || tc.state == control.HandoverKept || tc.name == "the service refuses") {
			t.Errorf("%s: calls %v", tc.name, e.r.order)
		}
	}
}

func TestTheRemovalOfAHandoverWithoutATerminalNeedsTheNameAndClosesNamedPorts(t *testing.T) {
	e := newRemovalEnv(t)
	e.r.plans = []control.StackRemovePlan{shopPlan()}
	bound := []string{"--fingerprint", e.proposal().Fingerprint, "--close-port", "8081/tcp"}
	_, _, errOut := e.approve("", bound...)
	bound = append(bound, "--confirm", "--expect-effect", effectOfRun(t, errOut))
	if code, _, errOut := e.approve("", bound...); code != 2 || !strings.Contains(errOut, "--confirm-stack shop") || len(e.r.order) != 0 {
		t.Errorf("without the name: code %d, stderr %q", code, errOut)
	}
	e.r.plans = []control.StackRemovePlan{shopPlan(), shopPlan(), restPlan()}
	code, out, errOut := e.approve("", append(bound, "--confirm-stack", "shop")...)
	if code != 0 || decode(t, out)["state"] != control.HandoverRemoved || decode(t, out)["commit"] == "" {
		t.Errorf("code %d, stdout %q, stderr %q", code, out, errOut)
	}
	if want := []string{"service", "route.remove shop.example.org", "firewall.close 8081 tcp", "service"}; !slices.Equal(e.r.order, want) || !slices.Equal(e.r.hooks(), []string{"blog"}) {
		t.Errorf("order = %v, hooks %v", e.r.order, e.r.hooks())
	}
}

// removalEnv is the old host after the new one proved the first run of the stack.
type removalEnv struct {
	*handoverEnv
	r *removeFixture
}

func newRemovalEnv(t *testing.T) *removalEnv {
	t.Helper()
	r := newRemoveFixture(t)
	r.plans = []control.StackRemovePlan{shopPlan(), shopPlan(), restPlan()}
	e := &removalEnv{handoverEnv: newHandoverEnv(t, r.handlers), r: r}
	key, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatal(err)
	}
	ctx, receipt := context.Background(), handover.NewReceipt()
	e.id = "m-" + randomHexText(16)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err = e.m.Export(ctx, stationOffice, control.StationHandoverExportArgs{ID: e.id, Stack: "shop", Recipient: key.Recipient().String(), TargetName: "new-host"})
	must(err)
	e.proposal().State = control.ProposalApproving
	w, err := e.m.Begin(ctx, control.HandoverArgs{ID: e.id, Stack: "shop", Proposal: e.info().Proposal})
	must(err)
	must(errors.Join(e.Stop(ctx, "shop"), os.WriteFile(w.File, []byte("archive"), 0o600)))
	sum := sha256.Sum256([]byte("archive"))
	_, err = e.m.Done(ctx, control.HandoverDoneArgs{ID: e.id, Stack: "shop", Outcome: control.HandoverOutcomeDone, Size: 7, SHA256: hex.EncodeToString(sum[:]), ReceiptSHA256: handover.ReceiptSum(receipt)})
	must(err)
	_, err = e.m.Read(stationOffice, control.StationHandoverReadArgs{ID: e.id})
	must(err)
	_, err = e.m.Remove(ctx, stationOffice, control.StationHandoverRemoveArgs{ID: e.id, Receipt: receipt})
	must(err)
	root, oldFolders := deploySetup, folders
	e.start()
	deploySetup = root
	folders.euid = func() int { return 0 }
	t.Cleanup(func() { folders = oldFolders })
	return e
}
