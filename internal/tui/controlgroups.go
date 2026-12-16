package tui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
)

// A group only orders the list of this control station: it is never sent to a host and grants nothing. Setting and
// renaming go through `sudo qhost control group`, asked like every change of the host, and the list is read again after.

const (
	actCtlGroup       kittui.ActionID = "ctlgroup"
	actCtlGroupRename kittui.ActionID = "ctlgrouprename"

	formCtlGroup       formKind = 984
	formCtlGroupRename formKind = 985
)

// The choices of the group form that are no group name.
const (
	groupChoiceNone = "none"
	groupChoiceNew  = "new"
	groupChoiceOld  = "g:"
)

// ctlGroupWork is what the open group form is about: the host to put into a group, or the group to rename.
type ctlGroupWork struct{ host, group string }

func controlGroupKeys() []kittui.Action {
	return []kittui.Action{act(actCtlGroup, kittui.LevelLetter, textKeyCtlGroup, "g"), act(actCtlGroupRename, kittui.LevelLetter, textKeyCtlGroupRename, "b")}
}

// groupSubject is the host the group actions work on, the open one or the marked one; none on a group row.
func (m *Model) groupSubject() (control.HostEntry, bool) {
	if m.ctl.open {
		return m.openHostEntry()
	}
	return m.selectedHost()
}

// groupInFocus is the group the rename action works on: the group of the host in focus, or the marked group row.
func (m *Model) groupInFocus() string {
	if h, ok := m.groupSubject(); ok {
		return h.Group
	}
	if m.ctl.open {
		return ""
	}
	g, _ := m.ctl.list.SelectedGroup()
	return g
}

func (m *Model) controlGroupHints() []kittui.Hint {
	var hints []kittui.Hint
	if _, ok := m.groupSubject(); ok {
		hints = append(hints, kittui.Hint{Action: actCtlGroup, Label: textKeyCtlGroup, Priority: 3})
	}
	if m.groupInFocus() != "" {
		hints = append(hints, kittui.Hint{Action: actCtlGroupRename, Label: textKeyCtlGroupRename, Priority: 3})
	}
	return hints
}

// groupNames are the groups the hosts read last belong to, sorted.
func (m *Model) groupNames() []string {
	var names []string
	for _, h := range m.ctl.entries {
		if h.Group != "" && !slices.Contains(names, h.Group) {
			names = append(names, h.Group)
		}
	}
	slices.Sort(names)
	return names
}

// controlGroupAction opens the form of a group key; a key that does not apply does nothing.
func (m *Model) controlGroupAction(id kittui.ActionID) tea.Cmd {
	if id == actCtlGroupRename {
		old := m.groupInFocus()
		if old == "" {
			return nil
		}
		m.ctl.grp = ctlGroupWork{group: old}
		f := m.newSettingsForm(formCtlGroupRename, textTitleCtlGroupRename, []kittui.FormField{textField("name", textFieldCtlGroupRename, textHintCtlGroupName, old)})
		if f != nil {
			f.form.SetLead(textLeadCtlGroupRename)
		}
		return m.openForm(f)
	}
	h, ok := m.groupSubject()
	if !ok {
		return nil
	}
	m.ctl.grp = ctlGroupWork{host: h.Name, group: h.Group}
	choices := []kittui.Choice{choice(groupChoiceNone, textCtlGroupNone)}
	for _, g := range m.groupNames() {
		choices = append(choices, kittui.Choice{ID: kittui.ChoiceID(groupChoiceOld + g), Label: dataLabel(kittui.Escape(g))})
	}
	choices = append(choices, choice(groupChoiceNew, textCtlGroupNew))
	current := groupChoiceNone
	if h.Group != "" {
		current = groupChoiceOld + h.Group
	}
	f := m.newSettingsForm(formCtlGroup, textTitleCtlGroup, []kittui.FormField{
		choiceField("group", textFieldCtlGroup, textHintCtlGroup, choices, current),
		textField("name", textFieldCtlGroupNew, textHintCtlGroupName, ""),
	})
	if f != nil {
		f.form.SetLead(textLeadCtlGroup)
	}
	return m.openForm(f)
}

// submitGroupForm checks the form of a group and opens the question with the exact command.
func (m *Model) submitGroupForm(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	t, w := m.text, m.ctl.grp
	name := strings.TrimSpace(v["name"].Text)
	if f.kind == formCtlGroupRename {
		to, err := pairings.CleanGroupName(name)
		switch {
		case err != nil:
			f.problems(m.bad("name", textProblemCtlGroupName))
		case to != w.group && slices.Contains(m.groupNames(), to):
			f.problems(m.bad("name", textProblemCtlGroupTaken))
		case to == w.group:
			m.dropForm()
		default:
			m.dropForm()
			args := []string{"control", "group", "rename", "--", w.group, to}
			m.askGroup(textTitleCtlGroupRename, t.Lookup(textAskCtlGroupRename, kittui.Escape(w.group), kittui.Escape(to)), args)
		}
		return nil
	}
	group := ""
	switch c := string(v["group"].Choice); {
	case c == groupChoiceNew:
		var err error
		if group, err = pairings.CleanGroupName(name); err != nil {
			f.problems(m.bad("name", textProblemCtlGroupName))
			return nil
		}
	case strings.HasPrefix(c, groupChoiceOld):
		group = strings.TrimPrefix(c, groupChoiceOld)
	}
	m.dropForm()
	if group == w.group {
		return nil
	}
	// The host goes as --host=name and the group after "--", so that no name can be read as an option.
	host, shown := "--host="+w.host, kittui.Escape(w.host)
	if group == "" {
		m.askGroup(textTitleCtlGroup, t.Lookup(textAskCtlGroupClear, shown), []string{"control", "group", "clear", host})
		return nil
	}
	m.askGroup(textTitleCtlGroup, t.Lookup(textAskCtlGroupSet, shown, kittui.Escape(group)), []string{"control", "group", "set", host, "--", group})
	return nil
}

// askGroup asks for the change with sudo; the list is read again after it.
func (m *Model) askGroup(title kittui.TextID, question string, args []string) {
	args = append(slices.Clone(args[:3]), append([]string{"--output", "json"}, args[3:]...)...)
	m.askSudo(sudoAsk{title: title, question: question, consequence: m.text.Lookup(textWhatCtlGroup), args: args,
		run: func() tea.Cmd {
			return m.runHost(HostRequest{Args: args}, func(out []byte, err error) tea.Cmd {
				var done struct {
					Result string `json:"result"`
				}
				if !(sudoRun{out: out}).decode(&done) || done.Result == "" {
					m.stationFailed(textCtlGroupFailed, out, err)
				}
				return m.readHosts(false)
			})
		}})
}
