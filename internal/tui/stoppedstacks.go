package tui

import (
	"context"
	"errors"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// FirstDeployer is implemented by a Backend that can start the first run of a stack that is stopped and was never
// deployed.
type FirstDeployer interface {
	DeployFirst(ctx context.Context, stack string) (control.DeployResult, error)
}

// DeployFirst implements FirstDeployer.
func (b *ChannelBackend) DeployFirst(ctx context.Context, stack string) (res control.DeployResult, err error) {
	err = b.call(ctx, control.DeployCommand, control.DeployArgs{Stack: stack, First: true}, &res)
	return res, err
}

// deployByPerson rolls the stack out, also one that was bound stopped and never deployed. The approval of a proposal
// does not go this way.
func deployByPerson(ctx context.Context, b Backend, stack string) (control.DeployResult, error) {
	res, err := b.Deploy(ctx, stack)
	var remote *control.Error
	if first, ok := b.(FirstDeployer); ok && errors.As(err, &remote) && remote.Code == control.CodeStackStopped {
		return first.DeployFirst(ctx, stack)
	}
	return res, err
}

// The texts of binding a folder with its stacks stopped.
const (
	textFieldFolderStart kittui.TextID = "field.folderstart"
	textHintFolderStart  kittui.TextID = "hint.folderstart"
	textStartRun         kittui.TextID = "folderstart.run"
	textStartStopped     kittui.TextID = "folderstart.stopped"
	textFolderStopped    kittui.TextID = "folderstart.note"
)

func folderStartEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textFieldFolderStart: "Stacks",
		textHintFolderStart:  "stopped: none starts before its data is restored from a backup",
		textStartRun:         "start",
		textStartStopped:     "stay stopped",
		textFolderStopped:    "Its stacks stay stopped. Restoring the data of one from a backup starts it; rolling one out starts it without that data.",
	}
}

func folderStartGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textFieldFolderStart: "Stacks",
		textHintFolderStart:  "gestoppt: keiner startet, bevor seine Daten aus einem Backup zurück sind",
		textStartRun:         "starten",
		textStartStopped:     "bleiben gestoppt",
		textFolderStopped:    "Seine Stacks bleiben gestoppt. Stellst du die Daten eines Stacks aus einem Backup wieder her, startet er; rollst du ihn aus, startet er ohne diese Daten.",
	}
}

// folderStartField asks whether the stacks of the folder to add start at once.
func folderStartField() kittui.FormField {
	return choiceField("start", textFieldFolderStart, textHintFolderStart,
		[]kittui.Choice{choice("run", textStartRun), choice("stopped", textStartStopped)}, "run")
}

// submitFolderForm keeps the answer to folderStartField for the flow and inspects the folder.
func (m *Model) submitFolderForm(f *settingsForm, path string) tea.Cmd {
	m.set.addStopped = f.form.Values()["start"].Choice == "stopped"
	return m.submitFolder(f, path)
}

// keepStopped takes the answer of the folder form into the flow. An adoption and a proposal do not come from that form.
func (m *Model) keepStopped(flow *addFlow) {
	flow.stopped = m.set.addStopped && flow.foreign == nil && flow.proposal == nil && !flow.remote
}

// stoppedLines say before the confirmation that the stacks stay stopped, and what starts them.
func (m *Model) stoppedLines(flow *addFlow, width int) []string {
	if !flow.stopped {
		return nil
	}
	return m.wrapped(detailIndent, kittui.StyleText, m.text.Lookup(textFolderStopped), width)
}
