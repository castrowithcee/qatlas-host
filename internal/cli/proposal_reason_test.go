package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func TestProposalSubmitSendsTheReason(t *testing.T) {
	useFolderHost(t)
	var got control.ProposalSubmitArgs
	startFakeService(t, fakeHandlers{control.ProposalSubmitCommand: func(raw json.RawMessage) any {
		_ = json.Unmarshal(raw, &got)
		p := proposalInfo("p-0123456789abcdef", control.ProposalOpen)
		p.Reason = got.Reason
		return p
	}})
	withStdin(t, strings.NewReader(`{"path":"/srv/stacks"}`))
	code, stdout, stderr := run(t, "proposal", "submit", "--kind", "source-add", "--reason", "Example stacks for the demo.")
	if code != 0 || got.Reason != "Example stacks for the demo." || !strings.Contains(stdout, "Example stacks for the demo.") {
		t.Fatalf("code %d, sent %+v, stdout %q, stderr %q", code, got, stdout, stderr)
	}
}

func TestProposalShowAndListCarryTheReasonAsTextOfOthers(t *testing.T) {
	useFolderHost(t)
	long := "Example reason \x1b[31mwith a control character and more words than the column holds."
	info := proposalInfo("p-0123456789abcdef", control.ProposalOpen)
	info.Reason = long
	startFakeService(t, fakeHandlers{
		control.ProposalShowCommand: func(json.RawMessage) any {
			return control.ProposalShowResult{ProposalInfo: info, Content: json.RawMessage(`{"path":"/srv/stacks"}`)}
		},
		control.ProposalListCommand: func(json.RawMessage) any {
			return control.ProposalListResult{Proposals: []control.ProposalInfo{info}}
		},
	})
	code, stdout, stderr := run(t, "proposal", "show", "p-0123456789abcdef")
	if code != 0 || strings.Contains(stdout, "\x1b") || !strings.Contains(stdout, "with a control character and more words") {
		t.Fatalf("show: code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	code, stdout, stderr = run(t, "proposal", "list")
	if code != 0 || strings.Contains(stdout, "\x1b") || !strings.Contains(stdout, "Example reason") ||
		strings.Contains(stdout, "more words than the column holds") || !strings.Contains(stdout, "...") {
		t.Fatalf("list: code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}
