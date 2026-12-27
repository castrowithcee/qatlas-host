// Package controlview is the view of a control station in a terminal interface: the list of the coupled hosts, the view
// of one host and what can be done with it. The interface of a host and the one of the own control station of a person
// show it, each through its own Shell. It builds for every system.
package controlview

import (
	"bytes"
	"context"
	"encoding/json"
	"time"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// Reader reads the coupled hosts; refresh asks the hosts now and waits for their answers.
type Reader interface {
	ControlHosts(ctx context.Context, refresh bool) (control.HostsResult, error)
}

// Shell is the interface around the view: what it is drawn with, and the forms, questions and commands it asks for.
type Shell interface {
	Text() kittui.Translator
	// Lang is the language of Text, for texts that are in no catalog.
	Lang() string
	Styles() kittui.Styles
	Loc() *time.Location
	Now() time.Time
	Ctx() context.Context
	// Source reads the hosts; nil where nothing answers. A Source that is a Proposer also takes proposals.
	Source() Reader

	// Deliver is a message that runs apply in the event loop.
	Deliver(apply func()) tea.Msg
	// Then is a message that runs apply in the event loop and then its command.
	Then(apply func() tea.Cmd) tea.Msg
	// After runs apply in the event loop once d has passed.
	After(d time.Duration, apply func() tea.Cmd) tea.Cmd
	// AreaOn takes whether the control station is on there and reports whether the view left the screen for that.
	AreaOn(on bool) (left bool)

	// ListView draws a list and ScrollPart the lines of a text that scrolls, at row y of the workspace, and register them
	// for the mouse. targets count from the first cell of the first line.
	ListView(list *kittui.List, width, height, y int) string
	// CardsOver draws the cards at the top of a page and below them the page, which draw makes in the rows left.
	CardsOver(list *kittui.List, cards []tuiparts.Card, width, height int, draw func(height int) string) string
	ScrollPart(area *kittui.ScrollArea, lines []string, targets []kittui.Target, width, height, y int) string
	// Leave moves the focus to the line above the view, Back is esc in list.
	Leave()
	Back(list *kittui.List, msg tea.KeyPressMsg)

	// Fail and Warn show a problem, Note an information. WarnAbout is Warn about the cause id, which Settle takes back.
	WarnAbout(id, text string)
	Settle(id string)
	Fail(err error)
	Warn(text string)
	Note(text string)

	// OpenForm shows f and gives its values to View.Submit on save. DropForm closes it, Problems shows what is wrong in it.
	OpenForm(f *Form)
	DropForm()
	Problems(ps ...kittui.FormProblem)
	// Confirm shows a question whose answer yes runs yes.
	Confirm(q Question, yes func() tea.Cmd)
	// AskCommand shows q as the question of c and runs c on yes.
	AskCommand(q Question, c Command)
	// RunCommand runs c without a question, for one that only reads.
	RunCommand(c Command) tea.Cmd
	// Notice shows a message, Show one over the whole workspace that is the only holder of its lines.
	Notice(title string, lines []kittui.DialogLine)
	Show(title kittui.TextID, question string, lines []kittui.DialogLine)
	// ShowText is Show for lines that hold text, with an answer that copies it and leaves the message open.
	ShowText(title kittui.TextID, question string, lines []kittui.DialogLine, text string)
	// CommandFailed says why a command that printed out and ended with err gave no answer, Problem says it in one sentence.
	CommandFailed(title kittui.TextID, out []byte, err error)
	Problem(out []byte, err error) string
	// AfterCommand reads again what a pairing or a new key of the station changed beside this view.
	AfterCommand() tea.Cmd
}

// Question is what a person confirms. Answer is the word of yes, empty for the usual one.
type Question struct {
	Title             kittui.TextID
	Text, Consequence string
	Lead              []kittui.DialogLine
	Answer            kittui.TextID
}

// Command is a command of 'qhost control' with JSON output.
type Command struct {
	// Args are the arguments after qhost.
	Args []string
	// Secret is its standard input. The shell overwrites it once the command ended or the answer was not yes.
	Secret []byte
	// Live shows what the command says while it runs, for one that takes a while.
	Live bool
	// Start, where set, is called when the command starts, after the person confirmed it.
	Start func()
	// Done gets what it printed and the error it ended with.
	Done func(out []byte, err error) tea.Cmd
}

// formKind says what a form is about.
type formKind int

const (
	formCtlUpdates formKind = iota
	formCtlRecipe
	formCtlRecipeSet
	formCtlService
	formCtlWithdraw
	formCtlRestart
	formCtlUpdate
	formCtlDeploy
	formCtlContainer
	formCtlCheck
	formCtlGroup
	formCtlGroupRename
	formCtlRoute
	formCtlDevice
	formCtlDeviceName
	formCtlDeviceText
	formCtlDeviceRole
	formCtlDeviceImport
	formCtlProfile
	formPair
)

// Form is a form of the view.
type Form struct {
	kind        formKind
	Title, Lead kittui.TextID
	Fields      []kittui.FormField
	// direct are the actions the host permitted when the form was opened, args what an earlier form gave.
	direct []string
	args   control.ControlProposeArgs
}

// ask opens a form.
func (m *View) ask(kind formKind, title, lead kittui.TextID, fields []kittui.FormField) tea.Cmd {
	m.OpenForm(&Form{kind: kind, Title: title, Lead: lead, Fields: fields})
	return nil
}

// Submit takes the values of a saved form.
func (m *View) Submit(f *Form, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	switch f.kind {
	case formCtlGroup, formCtlGroupRename:
		return m.submitGroupForm(f, v)
	case formCtlRoute:
		return m.submitRouteForm(v)
	case formCtlDevice, formCtlDeviceName, formCtlDeviceText, formCtlDeviceRole, formCtlDeviceImport:
		return m.submitDevice(f.kind, v)
	case formCtlProfile:
		return m.submitProfile(v)
	case formPair:
		return m.submitPair(v)
	}
	return m.submitCtlForm(f, v)
}

// decode reads the JSON answer of a command into v; false when it printed none.
func decode(out []byte, v any) bool {
	out = bytes.TrimSpace(out)
	return len(out) > 0 && json.Unmarshal(out, v) == nil
}

func (m *View) bad(field string, cause kittui.TextID, args ...any) kittui.FormProblem {
	return kittui.FormProblem{Field: kittui.FieldID(field), Cause: m.Text().Lookup(cause, args...), NextStep: m.Text().Lookup(tuiparts.TextFormFix)}
}

// line, wrapped, framed and fieldLines draw with the styles of the shell.
func (m *View) line(indent int, style kittui.TextStyle, text string, width int) string {
	return tuiparts.Line(m.Styles(), indent, style, text, width)
}

func (m *View) wrapped(indent int, style kittui.TextStyle, text string, width int) []string {
	return tuiparts.Wrapped(m.Styles(), indent, style, text, width)
}

func (m *View) framed(title string, width int, build func(width int) []string) []string {
	return tuiparts.Framed(m.Styles(), title, "", width, 0, build)
}

// field is a label and a value in its tone.
type field struct {
	label, value string
	tone         kittui.TextStyle
}

// panelFields draws fields inside a panel, whose builders indent by detailIndent and get that much more width.
func (m *View) panelFields(fields []field, w int) []string {
	all := make([]tuiparts.Field, len(fields))
	for i, f := range fields {
		all[i] = tuiparts.Field{Label: f.label, Value: f.value, Tone: f.tone}
	}
	lines := tuiparts.FieldLines(m.Styles(), all, w-2)
	for i := range lines {
		lines[i] = "  " + lines[i]
	}
	return lines
}
