package tui

import (
	"context"
	"encoding/json"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/proposals"
)

// deviceProposals is a host service with one proposal of the control station office for the device laptop.
func deviceProposals(t *testing.T) (*fakeHostProposals, hostchange.Admission, control.ProposalInfo) {
	t.Helper()
	a := hostchange.Admission{ID: "laptop", Role: "propose", Key: strings.Fields(demoKey(t, 9))[1], By: "office"}
	change := control.ProposalHostChange{Action: hostchange.ActionControlAdmit, Args: a.Args()}
	content, err := json.Marshal(change)
	if err != nil {
		t.Fatal(err)
	}
	store := proposals.New(t.TempDir(), "", func() time.Time { return at(30, 9, 0) }, slog.New(slog.DiscardHandler),
		func(_ context.Context, _ string, content json.RawMessage) (any, *control.Error) { return content, nil }, proposals.IDPrefix(control.HostProposalIDPrefix))
	p, err := store.SubmitAs(t.Context(), proposals.Submitter{UID: 4301, Station: "office"},
		control.ProposalSubmitArgs{Kind: control.ProposalKindStationDevice, Content: content})
	if err != nil {
		t.Fatal(err)
	}
	info := p.ProposalInfo
	info.ID = "h-0009"
	return &fakeHostProposals{list: []control.ProposalInfo{info}, content: map[string]control.ProposalHostChange{info.ID: change}}, a, info
}

func TestADeviceProposalWarnsAndIsAppliedBoundToWhatWasShown(t *testing.T) {
	for lang, warning := range map[i18n.Lang]string{
		i18n.English: "This gives another device access to this host: laptop, with the role propose, proposed by the control station office.",
		i18n.German:  "Das gibt einem weiteren Gerät Zugang zu diesem Host: laptop, mit der Rolle propose, vorgeschlagen von der Control station office.",
	} {
		h, a, info := deviceProposals(t)
		m, f := systemModel(t, lang, wideWidth, 60)
		toProposalsPage(t, m, h)
		if lang == i18n.English {
			contains(t, m, "device access", "control station office")
		}
		for _, key := range []string{"enter", "y"} {
			send(m, key)
			if screen := flat(m.render()); !strings.Contains(screen, warning) || !strings.Contains(screen, a.Fingerprint()) {
				t.Fatalf("after %s the screen lacks the warning or the fingerprint:\n%s", key, screen)
			}
		}
		if len(f.reqs) != 0 {
			t.Fatalf("something ran before the answer: %v", f.reqs)
		}
		f.report = appliedReport(hostchange.ActionControlAdmit)
		send(m, "y")
		want := []string{"host", "apply", "--proposal", info.ID, "--fingerprint", info.Fingerprint, "--confirm", "--output", "json"}
		if len(f.execs) != 1 || !slices.Equal(f.execs[0].Args[2:], want) {
			t.Fatalf("ran %v, want %v", f.execs, want)
		}
	}
}

func TestADeviceProposalWithAnotherKeyThanItsFingerprintCoversCannotBeApproved(t *testing.T) {
	h, a, info := deviceProposals(t)
	other := a
	other.Key = strings.Fields(demoKey(t, 10))[1]
	h.content[info.ID] = control.ProposalHostChange{Action: hostchange.ActionControlAdmit, Args: other.Args()}
	m, f := systemModel(t, i18n.English, wideWidth, 60)
	toProposalsPage(t, m, h)
	send(m, "y", "y", "enter", "y")
	contains(t, m, "does not belong to its content")
	if len(f.execs)+len(f.bgs) != 0 {
		t.Fatalf("ran %v", f.reqs)
	}
}

func TestADeviceProposalTakesNoTickAndNoPartInABatch(t *testing.T) {
	h, _, info := deviceProposals(t)
	demo := demoHostProposals(t)
	info.Expires = at(30, 1, 0) // expires first, so it stands first
	h.list = append([]control.ProposalInfo{info}, demo.list...)
	for id, c := range demo.content {
		h.content[id] = c
	}
	m, root := batchModel(t, newInboxBackend(), h, nil)
	tickRows(m, 0)
	if n := m.tickedCount(); n != 0 {
		t.Fatalf("%d ticked", n)
	}
	contains(t, m, "decided on its own")
	// A selection built directly, with the device marked ready as if the list and the question had let it through.
	ref := propRef{host: true, id: info.ID}
	it := &batchItem{inboxRow: inboxRow{ref: ref, info: info}, fingerprint: info.Fingerprint, verdict: batchReady}
	m.batch = &propBatch{gen: 1, page: "inbox", items: []*batchItem{it}}
	drain(m, m.batchStep(m.batch))
	if len(root.bgs) != 0 || it.verdict != batchExcluded || it.why != m.text.Lookup(textBatchDevice) {
		t.Fatalf("ran %v, verdict %v: %s", commandsRun(root), it.verdict, it.why)
	}
}
