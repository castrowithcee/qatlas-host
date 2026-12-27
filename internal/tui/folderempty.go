package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// freshCase says the case brings no file of its own: the folder is missing or empty and gets a clone or a new
// empty repository.
func freshCase(c string) bool { return c == control.SourceCaseClone || c == control.SourceCaseEmpty }

// inspectFolder is inspectFolderURL for a folder without an address.
func inspectFolder(ctx context.Context, b Backend, host Folders, path string, include []string) (any, error) {
	return inspectFolderURL(ctx, b, host, path, "", include)
}

// inspectProposalFolder is inspectFolder for the folder of a proposal. A missing or empty folder is cloned when the
// proposal carries an address, so only then, and only for that case, the folder is inspected again with it: every
// other case is what it is without the address.
func inspectProposalFolder(ctx context.Context, b Backend, host Folders, path, url string, include []string) (any, error) {
	got, err := inspectFolder(ctx, b, host, path, include)
	if in, ok := got.(inspected); err != nil || !ok || url == "" || in.flow.res.Case != control.SourceCaseEmpty {
		return got, err
	}
	return inspectFolderURL(ctx, b, host, path, url, include)
}

// askEmpty asks what a missing or empty folder becomes: an empty stack folder without a remote, or the clone of a
// repository. A proposal without an address (one with an address is inspected as a clone) offers the empty folder
// only, since approving it with a remote would not be the proposal.
func (m *Model) askEmpty(flow *addFlow) {
	t, res := m.text, flow.res
	// The last question shows the command that yes runs without root.
	final := func(width int) []string { return append(m.inspectionLines(flow, width), m.sudoLines(flow, width)...) }
	answers := []kittui.Answer{{Action: actYes, Label: textAnswerCreateEmpty}, {Action: actWithRemote, Label: textAnswerCloneRepo},
		{Action: actNo, Label: textAnswerCancel}}
	if flow.proposal != nil {
		answers = []kittui.Answer{answers[0], answers[2]}
	}
	m.askSheet(flow.title(), m.finalQuestion(flow, t.Lookup(textAskFolderEmpty, res.Path)), m.finalConsequence(flow, textWhatFolderEmpty), final,
		answers, m.lastStep(flow, func() tea.Cmd { return m.addFolder(flow) }))
	if m.modal != nil && flow.proposal == nil {
		m.modal.alt = func() tea.Cmd { return m.openForm(m.folderURLForm()) }
	}
}

// emptyChangeLines are the changes of a missing or empty folder that is not cloned.
func (m *Model) emptyChangeLines(flow *addFlow, text func(string) []string) []string {
	var lines []string
	if flow.missing {
		lines = append(lines, text(m.text.Lookup(textChangeCreate))...)
	}
	if flow.url != "" {
		return append(lines, text(m.text.Lookup(textChangeClone))...)
	}
	return append(lines, text(m.text.Lookup(textChangeEmpty))...)
}

// afterURL takes the address of a missing or empty folder. The folder is inspected again with it, because the
// effect of adding belongs to the clone and not to the empty folder; every other case goes on to the probe of the
// host key.
func (m *Model) afterURL(url string) tea.Cmd {
	flow := m.set.add
	flow.url = url
	if flow.res.Case != control.SourceCaseEmpty {
		return m.probeFolder()
	}
	path, include, foreign := flow.res.Path, flow.include, flow.foreign
	if m.euid() != 0 {
		return m.inspectSudoURL(path, url, foreign, nil, include, flow.engine)
	}
	ctx, host := m.engineCtx(flow.engine), m.folders
	if host == nil {
		return nil
	}
	return m.writeCall(opInspect, path, func(b Backend) (any, error) {
		got, err := inspectFolderURL(ctx, b, host, path, url, include)
		if in, ok := got.(inspected); ok {
			// The engine was chosen before the folder was asked about.
			in.flow.foreign, in.flow.engineSet = foreign, true
		}
		return got, err
	})
}

// afterInspection goes on after the inspection of a folder: a clone whose address is known goes to the probe of the
// host key, else the engine is asked and the question of the case follows.
func (m *Model) afterInspection(flow *addFlow) tea.Cmd {
	m.keepStopped(flow)
	if flow.url != "" && flow.res.Case == control.SourceCaseClone {
		return m.probeFolder()
	}
	if !m.askEngine(flow) {
		return m.showWithOver(flow)
	}
	return nil
}

// showWithOver shows the inspection once it is known which limits the stacks of the folder go over.
func (m *Model) showWithOver(flow *addFlow) tea.Cmd {
	stacks := len(flow.res.Stacks)
	if flow.remote || flow.res.Case == control.SourceCaseReject {
		stacks = 0
	}
	return m.withOver(flow.engine, stacks, func(note string) tea.Cmd {
		flow.over = note
		m.showInspection(flow)
		return nil
	})
}

// fresh adds what the host tells of a folder the service would create: the address of a clone, and whether it is missing.
func (f *addFlow) fresh(host Folders, path, url string) (err error) {
	if f.res.Case == control.SourceCaseClone {
		f.url = url
	}
	if freshCase(f.res.Case) {
		f.missing, err = host.Missing(path)
	}
	return err
}
