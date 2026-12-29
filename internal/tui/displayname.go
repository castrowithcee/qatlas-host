package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/displayname"
)

// The display name of the host is a setting of the whole host, not a preference of this device: it sits in
// Settings > Host and is read with the switch for free proposals. It is the file only root
// writes, so a change runs like the others there: `sudo qhost host display-name set|clear` after a question.

// fieldDisplayName is the field of Settings > Host that holds the name; it exists once the file was read.
const fieldDisplayName = "displayname"

// DisplayNameBackend is the part of the Backend, which a Backend may leave out, for the display name of the host. DisplayName reads the file; it
// reaches no service and needs no root, and a file that cannot be used is the Problem of its answer.
type DisplayNameBackend interface {
	DisplayName(ctx context.Context) (DisplayNameInfo, error)
}

// DisplayNameInfo is the display name of the host, empty when there is none. Problem says why the file cannot be
// used, in which case Name is empty and nothing may be written.
type DisplayNameInfo struct {
	Name    string
	Problem string
}

// displayRead is the last read of the name; known is false until one worked.
type displayRead struct {
	known bool
	info  DisplayNameInfo
}

// readDisplayName reads the name off the event loop; a failed read leaves it unknown.
func readDisplayName(ctx context.Context, b Backend) displayRead {
	r, ok := b.(DisplayNameBackend)
	if !ok {
		return displayRead{}
	}
	info, err := r.DisplayName(ctx)
	return displayRead{known: err == nil, info: info}
}

// displayNameFields is the field of Settings > Host: the name, or a read-only line naming the broken file.
func (m *Model) displayNameFields() []kittui.FormField {
	d := m.free.display
	switch {
	case !d.known:
		return nil
	case d.info.Problem != "":
		return []kittui.FormField{{ID: fieldDisplayName, Kind: kittui.FieldReadOnly, Label: textFieldDisplayName, Hint: textHintDisplayBroken,
			Value: kittui.FormValue{Text: d.info.Problem}}}
	}
	return []kittui.FormField{textField(fieldDisplayName, textFieldDisplayName, textHintDisplayName, d.info.Name)}
}

// displayNameChange is the change of the name that v asks for, none where it is the one read. A text that is no valid name
// is a problem.
func (m *Model) displayNameChange(v fieldValues) (changes []paneChange, problems []kittui.FormProblem) {
	d := m.free.display
	if _, ok := v[fieldDisplayName]; !ok || !d.known || d.info.Problem != "" {
		return nil, nil
	}
	name, err := displayname.Parse(v[fieldDisplayName].Text)
	if err != nil {
		return nil, []kittui.FormProblem{m.bad(fieldDisplayName, textDisplayBad, displayname.MaxRunes)}
	}
	if name == d.info.Name {
		return nil, nil
	}
	args := []string{"host", "display-name", "set", "--output", "json", "--", name}
	if name == "" {
		args = []string{"host", "display-name", "clear", "--output", "json"}
	}
	lead := m.changeLine(textFieldDisplayName, kittui.Escape(d.info.Name), kittui.Escape(name))
	return []paneChange{{fields: []kittui.FieldID{fieldDisplayName}, ask: func(then func()) { m.askDisplayName(args, lead, then) }}}, nil
}

// askDisplayName asks to change the name; y runs the command through sudo. then runs after the question ended
// however it ended, so a second change of the same save is asked next and never lost.
func (m *Model) askDisplayName(args []string, change string, then func()) {
	t := m.text
	m.askSudo(sudoAsk{title: textTitleDisplayName, question: t.Lookup(textAskDisplayName), consequence: t.Lookup(textWhatDisplayName), lead: dialogLines([]string{change}), args: args, drop: then,
		done: func(r sudoRun) tea.Cmd {
			defer then()
			var v struct {
				Name *string `json:"display_name"`
			}
			if !r.decode(&v) || v.Name == nil {
				m.failAs("displayname", r.problem)
				return nil
			}
			m.msgs.Settle("displayname")
			m.free.display = displayRead{known: true, info: DisplayNameInfo{Name: *v.Name}}
			m.done(t.Lookup(textDisplaySaved))
			return nil
		}})
}
