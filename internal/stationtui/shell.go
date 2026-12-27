package stationtui

import (
	"context"
	"errors"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/cli"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"

	"github.com/castrowithcee/qatlas-host/internal/controlview"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// stationMsg carries what an answer of the open station changes. out is what a command printed, which may be a secret.
type stationMsg struct {
	gen   int
	apply func() tea.Cmd
	out   []byte
}

// takeStation applies the answer, or drops one of a station that was locked since.
func (m *model) takeStation(msg stationMsg) tea.Cmd {
	if msg.gen != m.gen {
		clear(msg.out)
		return nil
	}
	return msg.apply()
}

// shell is the interface around the view of the station. A change runs in this process, so no question names a command.
// It belongs to one opening of the station, gen, so that what a command brings after the lock is known as late.
type shell struct {
	m   *model
	gen int
}

func (s shell) Text() kittui.Translator { return s.m.text }
func (s shell) Lang() string            { return string(uiprefs.Language(s.m.prefs.Language)) }
func (s shell) Styles() kittui.Styles   { return s.m.styles }
func (s shell) Loc() *time.Location     { return s.m.loc }
func (s shell) Now() time.Time          { return s.m.now() }

func (s shell) Ctx() context.Context {
	if s.m.live == nil {
		return s.m.ctx
	}
	return s.m.live
}

func (s shell) Source() controlview.Reader {
	if s.m.session == nil {
		return nil
	}
	return s.m.session
}

func (s shell) Deliver(apply func()) tea.Msg {
	return stationMsg{gen: s.gen, apply: func() tea.Cmd { apply(); return nil }}
}

func (s shell) Then(apply func() tea.Cmd) tea.Msg { return stationMsg{gen: s.gen, apply: apply} }

func (s shell) After(d time.Duration, apply func() tea.Cmd) tea.Cmd {
	return s.m.after(d, func(time.Time) tea.Msg { return stationMsg{gen: s.gen, apply: apply} })
}

func (s shell) AreaOn(bool) (left bool) { return false }

func (s shell) ListView(list *kittui.List, width, height, y int) string {
	view, targets := list.View(s.m.styles, width, height)
	s.m.body, s.m.wheel = append(s.m.body, kittui.OffsetTargets(targets, 0, y)...), list.Wheel
	return view
}

func (s shell) CardsOver(list *kittui.List, cards []tuiparts.Card, width, height int, draw func(height int) string) string {
	return s.m.cardsOver(list, cards, width, height, draw)
}

func (s shell) ScrollPart(area *kittui.ScrollArea, lines []string, targets []kittui.Target, width, height, y int) string {
	view, shown := area.View(s.m.styles, lines, targets, width, height)
	// The page takes no click on its text, so the zone of every target is the one of the text.
	for i := range shown {
		shown[i].Zone = kittui.ZoneDetail
	}
	s.m.wheel = area.Wheel
	s.m.body = append(s.m.body, kittui.OffsetTargets(shown, 0, y)...)
	return view
}

func (s shell) Leave() { s.m.move(tuiparts.ActUp) }

func (s shell) Back(list *kittui.List, msg tea.KeyPressMsg) {
	if _, handled := list.Update(msg); !handled {
		s.m.move(kittui.ActionBack)
	}
}

func (s shell) Fail(err error) { s.m.failed(err) }

func (s shell) Warn(text string) {
	s.m.say(kittui.MessageWarning, s.m.text.Lookup(kittui.TextWarning, text))
}

func (s shell) WarnAbout(id, text string) {
	s.m.msgs.Report(s.m.now(), id, kittui.MessageWarning, s.m.text.Lookup(kittui.TextWarning, text))
}

func (s shell) Settle(id string) { s.m.msgs.Settle(id) }

func (s shell) Note(text string) {
	s.m.say(kittui.MessageStatus, text)
}

func (s shell) OpenForm(f *controlview.Form) {
	s.m.openWindowForm(f.Title, f.Lead, f.Fields, func(form *kittui.Form) tea.Cmd {
		s.m.formOpen = form
		return s.m.ctl.Submit(f, form.Values())
	})
}

func (s shell) DropForm() {
	s.m.form.Close()
	s.m.formOpen = nil
}

func (s shell) Problems(ps ...kittui.FormProblem) {
	if s.m.formOpen != nil {
		s.m.formOpen.SetProblems(ps)
	}
}

func (s shell) Confirm(q controlview.Question, yes func() tea.Cmd) { s.confirm(q, yes, func() {}) }

func (s shell) confirm(q controlview.Question, yes func() tea.Cmd, no func()) {
	answer := q.Answer
	if answer == "" {
		answer = tuiparts.TextAnswerYes
	}
	s.m.openDialog(kittui.DialogSpec{Title: q.Title, Question: q.Text, Consequence: q.Consequence, Details: q.Lead,
		Answers: []kittui.Answer{{Action: tuiparts.ActYes, Label: answer}, {Action: tuiparts.ActNo, Label: tuiparts.TextAnswerCancel}},
		Default: tuiparts.ActNo, CloseOutside: tuiparts.ActNo}, func(act kittui.ActionID) (tea.Cmd, bool) {
		if act == tuiparts.ActYes {
			return yes(), true
		}
		no()
		return nil, true
	})
}

func (s shell) AskCommand(q controlview.Question, c controlview.Command) {
	s.m.secret = c.Secret
	drop := func() { clear(c.Secret) }
	s.confirm(q, func() tea.Cmd {
		s.m.secret = nil // the command owns it now
		return s.RunCommand(c)
	}, drop)
}

func (s shell) RunCommand(c controlview.Command) tea.Cmd {
	if s.m.busy != "" {
		clear(c.Secret)
		s.m.warn(tuiparts.TextActionBusy)
		return nil
	}
	s.m.busy = textBusyCommand
	if c.Start != nil {
		c.Start()
	}
	session := s.m.session
	return func() tea.Msg {
		out, err := session.Command(c.Args, c.Secret)
		clear(c.Secret)
		return stationMsg{gen: s.gen, out: out, apply: func() tea.Cmd {
			s.m.busy = ""
			return c.Done(out, err)
		}}
	}
}

func (s shell) notice(title kittui.TextID, question string, lines []kittui.DialogLine) {
	s.m.openDialog(kittui.DialogSpec{Title: title, Question: question, Notice: true, Details: lines, Default: tuiparts.ActNo, CloseOutside: tuiparts.ActNo,
		Answers: []kittui.Answer{{Action: tuiparts.ActNo, Label: tuiparts.TextAnswerClose}}}, nil)
}

func (s shell) Notice(title string, lines []kittui.DialogLine) {
	s.notice(tuiparts.TextTitleHostResult, title, lines)
}

func (s shell) Show(title kittui.TextID, question string, lines []kittui.DialogLine) {
	s.notice(title, question, lines)
}

func (s shell) ShowText(title kittui.TextID, question string, lines []kittui.DialogLine, text string) {
	s.m.openWholeDialog(kittui.DialogSpec{Title: title, Question: question, Notice: true, Details: lines, Default: tuiparts.ActNo, Answers: []kittui.Answer{
		{Action: kittui.ActionCopy, Label: kittui.TextKeyCopy}, {Action: tuiparts.ActNo, Label: tuiparts.TextAnswerClose}}}, func(act kittui.ActionID) (tea.Cmd, bool) {
		if act != kittui.ActionCopy {
			return nil, true
		}
		s.m.say(kittui.MessageResult, s.m.text.Lookup(kittui.TextCopyHandedOver))
		return tea.SetClipboard(text), false
	})
}

func (s shell) CommandFailed(title kittui.TextID, out []byte, err error) {
	lines := []kittui.DialogLine{{Text: s.Problem(out, err), Style: kittui.StyleWarn}}
	var f *cli.Failure
	if errors.As(err, &f) && f.NextStep != "" {
		lines = append(lines, kittui.DialogLine{Text: kittui.Escape(f.NextStep), Style: kittui.StyleHint})
	}
	s.Notice(s.m.text.Lookup(title), lines)
}

func (s shell) Problem(_ []byte, err error) string {
	var f *cli.Failure
	switch {
	case err == nil:
		return s.m.text.Lookup(textNoAnswer)
	case errors.As(err, &f):
		return kittui.Escape(f.Message)
	}
	return kittui.Escape(err.Error())
}

func (s shell) AfterCommand() tea.Cmd { return s.m.ctl.Read(false) }
