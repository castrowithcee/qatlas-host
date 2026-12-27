package tui

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The ids and values below are invented.
const (
	hovExportID  = "m-00000000000000000000000000000001"
	hovImportID  = "m-00000000000000000000000000000002"
	hovRemoveID  = "m-00000000000000000000000000000003"
	hovSum       = "abababababababababababababababababababababababababababababababab"
	hovFirstRow  = 3
	hovEffectFP  = "SHA256:effectfingerprintexample"
	hovKeyFP     = "SHA256:demodemodemodemodemodemodemodemodemodemodem"
	hovPortLine  = "  port 8080/tcp stays open in the firewall unless you have it closed"
	hovRecipient = "age1" + "qqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqq"
)

// handoverBackend adds an open proposal of each kind below those of kindsBackend and the handovers under way.
func handoverBackend() *fakeBackend {
	b := kindsBackend()
	add := func(id, kind string, hour int, content any) {
		s := at(30, hour, 0)
		b.proposals = append(b.proposals, control.ProposalInfo{ID: id, Kind: kind, State: control.ProposalOpen, Fingerprint: "fp-" + id,
			Station: "office", Submitted: s, Expires: s.Add(control.ProposalLifetime)})
		raw, _ := json.Marshal(content)
		b.proposalContents[id] = string(raw)
	}
	add("p-0030", control.ProposalKindStackHandoverExport, 15, control.ProposalHandoverExport{ID: hovExportID, Stack: "shop", TargetName: "host-b", Recipient: hovRecipient})
	add("p-0031", control.ProposalKindStackHandoverImport, 14, control.ProposalHandoverImport{ID: hovImportID, Stack: "shop", SourceName: "host-a",
		Recipient: hovRecipient, Size: 2048, SHA256: hovSum})
	add("p-0032", control.ProposalKindStackHandoverRemove, 13, control.ProposalHandoverRemove{ID: hovRemoveID, Stack: "shop", TargetName: "host-b"})
	setHandovers(b, []control.HandoverInfo{
		{ID: hovExportID, Side: control.HandoverSource, State: control.HandoverExportProposed, Stack: "shop", Station: "office", Peer: "host-b",
			Fingerprint: hovKeyFP, Created: at(30, 9, 0), Expires: at(31, 9, 0), Proposal: "p-0030"},
		{ID: hovImportID, Side: control.HandoverTarget, State: control.HandoverNeedsAdmin, Stack: "shop", Station: "office", Peer: "host-a",
			Fingerprint: hovKeyFP, SHA256: hovSum, Size: 2048, Received: 2048, Created: at(30, 8, 0), Expires: at(31, 8, 0),
			Note: "the import broke off"},
		{ID: "m-00000000000000000000000000000004", Side: control.HandoverSource, State: control.HandoverNeedsAdmin, Stack: "blog", Station: "office", Peer: "host-c",
			Created: at(30, 7, 0), Expires: at(31, 7, 0)},
		{ID: "m-00000000000000000000000000000005", Side: control.HandoverTarget, State: control.HandoverImported, Stack: "old", Station: "office", Peer: "host-d"},
	})
	return b
}

// handoverOpen opens the proposal at row without root; its commands run behind the recording hook.
func handoverOpen(t *testing.T, b *fakeBackend, row int) (*Model, *fakeRoot) {
	t.Helper()
	m, f := sudoProposalOpen(t, i18n.English, b, row, nil)
	f.reports = func([]string) string { return "" }
	return m, f
}

// effectRun makes the next run end as the first command does: with the effect and its fingerprint on standard error.
func effectRun(f *fakeRoot, lines ...string) {
	f.stderr, f.runErr = "Proposal p-0030, kind x:\n"+strings.Join(lines, "\n")+"\nEffect fingerprint: "+hovEffectFP+"\nqhost: not-confirmed: nothing was changed\n", errors.New("exit status 2")
}

func TestHandoverExportIsApprovedAfterReadingTheWholeEffect(t *testing.T) {
	b := handoverBackend()
	m, f := handoverOpen(t, b, hovFirstRow)
	contains(t, m, "stack handover: export", "host-b", control.HandoverFingerprint(hovRecipient))
	send(m, "y")
	bound := []string{"proposal", "approve", "p-0030", "--fingerprint", "fp-p-0030"}
	first := append(slices.Clone(bound), "--plan")
	showsCommand(t, m, first)
	if len(f.reqs) != 0 {
		t.Fatalf("a command ran before the answer: %+v", f.reqs)
	}
	effectRun(f, "  stack:    shop", "Move check:", "  warning: the stack stands still")
	send(m, "y")
	wantCommands(t, m, f, first)
	says(t, m, control.HandoverFingerprint(hovRecipient), "Compare it with the fingerprint the other host shows", "Move check:", "the stack stands still")
	send(m, "y")
	last := append(slices.Clone(bound), "--confirm", "--expect-effect", hovEffectFP, "--output", "json")
	showsCommand(t, m, last)
	f.stderr, f.runErr = "", nil
	f.reports = func([]string) string {
		return `{"proposal":"p-0030","handover":"` + hovExportID + `","stack":"shop","state":"ready","size":2048,"sha256":"` + hovSum +
			`","key_fingerprint":"` + control.HandoverFingerprint(hovRecipient) + `","journal_id":"j-1"}`
	}
	send(m, "y")
	wantCommands(t, m, f, first, last)
	if !f.reqs[len(f.reqs)-1].Live {
		t.Fatal("the work does not show its progress")
	}
	contains(t, m, "The stack shop was exported", control.HandoverFingerprint(hovRecipient))
	if len(b.proposalApproves) != 0 {
		t.Fatalf("the service was called directly: %v", b.proposalApproves)
	}
}

func TestHandoverImportAsksWhereTheStackGoesAndPassesIt(t *testing.T) {
	for name, tt := range map[string]struct {
		keys []string
		flag []string
	}{
		"default folder": {keys("ctrl+s"), nil},
		"own folder":     {seq(keys("tab"), typed("/srv/shop-new"), keys("ctrl+s")), []string{"--folder", "/srv/shop-new"}},
	} {
		t.Run(name, func(t *testing.T) {
			m, f := handoverOpen(t, handoverBackend(), hovFirstRow+1)
			contains(t, m, "stack handover: import", hovSum)
			send(m, "y")
			contains(t, m, "Folder")
			send(m, tt.keys...)
			effectRun(f, "preview of the import")
			args := append([]string{"proposal", "approve", "p-0031", "--fingerprint", "fp-p-0031"}, append(slices.Clone(tt.flag), "--plan")...)
			showsCommand(t, m, args)
			send(m, "y")
			says(t, m, hovSum, "Compare it with the checksum the other host shows", "preview of the import")
			wantCommands(t, m, f, args)
		})
	}
}

func TestHandoverRemoveNeedsTheNameAndTakesTheChoiceOfPorts(t *testing.T) {
	m, f := handoverOpen(t, handoverBackend(), hovFirstRow+2)
	send(m, "y")
	effectRun(f, "Goes:", "  container shop-web-1", "Stays:", hovPortLine, "  port 53/udp stays open in the firewall: used by another stack")
	send(m, "y")
	says(t, m, "container shop-web-1", "port 8080/tcp stays open")
	send(m, "y")
	contains(t, m, "8080/tcp")
	if strings.Contains(m.render(), "53/udp") {
		t.Fatal("a port that cannot be closed is offered")
	}
	send(m, "x", "ctrl+s")
	if len(f.reqs) != 1 || m.set.form == nil {
		t.Fatalf("the removal went on with a wrong name: %+v", f.reqs)
	}
	f.stderr, f.runErr = "", nil
	args := []string{"proposal", "approve", "p-0032", "--fingerprint", "fp-p-0032", "--confirm", "--expect-effect", hovEffectFP, "--confirm-stack", "shop", "--output", "json"}
	send(m, seq(keys("backspace"), typed("shop"), keys("ctrl+s"))...)
	showsCommand(t, m, args)
}

func TestHandoverEffectTheCommandRefusesIsOnlyShown(t *testing.T) {
	m, f := handoverOpen(t, handoverBackend(), hovFirstRow)
	send(m, "y")
	f.stderr, f.runErr = "  stack: shop\nblocked: the stack runs a job\nqhost: change-refused: the stack cannot be exported\n", errors.New("exit status 1")
	send(m, "y")
	contains(t, m, "cannot be approved now", "blocked: the stack runs a job", "cannot be exported")
	send(m, "esc")
	if len(f.reqs) != 1 {
		t.Fatalf("requests %+v", f.reqs)
	}
}

func TestHandoverEffectIsEscapedAndItsFingerprintChecked(t *testing.T) {
	if lines, fp := handoverEffectFor("a\x1b[31mred\x1b[0m\n\nEffect fingerprint: x y\nrest"); fp != "x y" || len(lines) != 1 || strings.Contains(lines[0], "\x1b") {
		t.Fatalf("lines %q, fingerprint %q", lines, fp)
	}
	if effectFingerprintShape.MatchString("--confirm") || effectFingerprintShape.MatchString("a b c d e f g h") {
		t.Fatal("a value that is no fingerprint is taken")
	}
}

// Nothing of the interface selects several proposals; the kinds of a handover must never join a bulk approval, which
// runs the kinds that isKindProposal names. This keeps them out of that set and in their own.
func TestTheKindsOfAHandoverAreApprovedOneByOne(t *testing.T) {
	for _, k := range control.HandoverProposalKinds() {
		if !isHandoverKind(k) || isKindProposal(k) {
			t.Errorf("%s: handover %v, kind proposal %v", k, isHandoverKind(k), isKindProposal(k))
		}
	}
}

func TestHandoversUnderWayStandInTheListAndTheEndedOnesDoNot(t *testing.T) {
	b := handoverBackend()
	m := proposalOpen(t, b, true, 0)
	send(m, "esc")
	contains(t, m, "stack handover: out", "stack handover: in", "export-proposed", "needs-admin", "shop with host-b")
	if strings.Contains(m.render(), "old with host-d") {
		t.Fatal("an ended handover is listed")
	}
	setHandovers(b, nil)
	m = proposalOpen(t, b, true, 0)
	send(m, "esc")
	if strings.Contains(m.render(), "stack handover: out") {
		t.Fatal("handovers are listed without any")
	}
}

func TestANeedsAdminHandoverOfTheTargetIsEndedWithResolve(t *testing.T) {
	b := handoverBackend()
	m, f := handoverOpen(t, b, hovFirstRow+4)
	contains(t, m, "Waits for an administrator", "the import broke off", hovKeyFP, hovSum, "resolve")
	send(m, "y")
	contains(t, m, "the stack runs rightly on this host")
	send(m, "enter", "down", "enter")
	contains(t, m, "nothing of the stack is left on this host")
	send(m, "ctrl+s")
	args := []string{"stack", "handover", "resolve", hovImportID, "--outcome", "failed", "--confirm", "--output", "json"}
	showsCommand(t, m, args)
	f.reports = func([]string) string { return `{"handover":"` + hovImportID + `","stack":"shop","state":"failed"}` }
	send(m, "y")
	wantCommands(t, m, f, args)
	contains(t, m, "The handover of the stack shop ended")
}

func TestANeedsAdminHandoverOfTheSourceNamesTheWayAndOffersNoKey(t *testing.T) {
	m, f := handoverOpen(t, handoverBackend(), hovFirstRow+5)
	contains(t, m, "Waits for an administrator", "sudo qhost stack start blog")
	if strings.Contains(m.render(), "resolve") {
		t.Fatal("the source offers a key to end it")
	}
	send(m, "y")
	if len(f.reqs) != 0 {
		t.Fatalf("a command ran: %+v", f.reqs)
	}
}
