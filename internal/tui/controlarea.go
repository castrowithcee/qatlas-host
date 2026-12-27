package tui

import (
	"context"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
	"time"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/controlview"
)

// areaControl lists the hosts this host is coupled to as a control station, see internal/controlview. It appears only
// while the purpose area control is on, between Deployment and Settings. The host service asks the hosts.
const areaControl kittui.AreaID = "control"

// HostsReader reads the coupled hosts from the host service. Where it also is a controlview.Proposer, the view of a host
// offers proposals.
type HostsReader = controlview.Reader

func (h *HostChannel) ControlHosts(ctx context.Context, refresh bool) (res control.HostsResult, err error) {
	timeout := client.CallTimeout
	if refresh {
		timeout = control.HostsTimeout
	}
	err = client.Do(ctx, h.endpoint, timeout, control.HostsCommand, control.HostsArgs{Refresh: refresh}, &res)
	return res, err
}

func (h *HostChannel) ControlProposals(ctx context.Context, host string) (res control.ControlProposalsResult, err error) {
	err = client.Do(ctx, h.endpoint, control.CoupledTimeout, control.ControlProposalsCommand, control.ControlProposalsArgs{Host: host}, &res)
	return res, err
}

func (h *HostChannel) ControlPropose(ctx context.Context, args control.ControlProposeArgs) (res control.StationProposal, err error) {
	err = client.Do(ctx, h.endpoint, control.CoupledTimeout, control.ControlProposeCommand, args, &res)
	return res, err
}

func (h *HostChannel) ControlWithdraw(ctx context.Context, args control.ControlWithdrawArgs) (res control.StationProposal, err error) {
	err = client.Do(ctx, h.endpoint, control.CoupledTimeout, control.ControlWithdrawCommand, args, &res)
	return res, err
}

func (h *HostChannel) ControlPermissions(ctx context.Context, host string) (res control.StationPermissionsResult, err error) {
	err = client.Do(ctx, h.endpoint, control.CoupledTimeout, control.ControlPermissionsCommand, control.ControlPermissionsArgs{Host: host}, &res)
	return res, err
}

func (h *HostChannel) ControlStationKey(ctx context.Context, host string) (res control.ControlStationKeyResult, err error) {
	err = client.Do(ctx, h.endpoint, control.CoupledTimeout, control.ControlStationKeyCommand, control.ControlPermissionsArgs{Host: host}, &res)
	return res, err
}

func (h *HostChannel) ControlOrders(ctx context.Context, host string) (res control.StationOrdersResult, err error) {
	err = client.Do(ctx, h.endpoint, control.CoupledTimeout, control.ControlOrdersCommand, control.ControlPermissionsArgs{Host: host}, &res)
	return res, err
}

func (h *HostChannel) ControlStackAllowed(ctx context.Context, host string) (res control.StationStackAllowedResult, err error) {
	err = client.Do(ctx, h.endpoint, control.CoupledTimeout, control.ControlStackAllowedCommand, control.ControlPermissionsArgs{Host: host}, &res)
	return res, err
}

func (h *HostChannel) ControlStackOrders(ctx context.Context, host string) (res control.StationStackOrdersResult, err error) {
	err = client.Do(ctx, h.endpoint, control.CoupledTimeout, control.ControlStackOrdersCommand, control.ControlPermissionsArgs{Host: host}, &res)
	return res, err
}

// controlState is the view with what decides whether it is shown. areaSrc reads the choice of the purpose area; nil
// keeps the area hidden.
type controlState struct {
	*controlview.View
	areaSrc func() bool
	on      bool
}

// readControlArea reads the choice of the purpose area again.
func (m *Model) readControlArea() {
	if m.ctl.areaSrc != nil {
		m.ctl.on = m.ctl.areaSrc()
	}
}

// buildControl makes the list of the area with the text.
func (m *Model) buildControl(text kittui.Translator) error {
	if m.ctl.View == nil {
		m.ctl.View = controlview.New(controlShell{m})
	}
	return m.ctl.Build(m.keys.Page(onControl), text)
}

// controlMsg carries what an answer changes in the view.
type controlMsg struct{ apply func() }

func (msg controlMsg) applyTo(*Model) { msg.apply() }

// controlShell is the interface of a host around the view: a change of the station runs as 'sudo qhost control …'.
type controlShell struct{ m *Model }

func (s controlShell) Text() kittui.Translator           { return s.m.text }
func (s controlShell) Lang() string                      { return string(s.m.lang) }
func (s controlShell) Styles() kittui.Styles             { return s.m.styles }
func (s controlShell) Loc() *time.Location               { return s.m.loc }
func (s controlShell) Now() time.Time                    { return s.m.now() }
func (s controlShell) Ctx() context.Context              { return s.m.ctx }
func (s controlShell) Source() controlview.Reader        { return s.m.hosts }
func (s controlShell) Deliver(apply func()) tea.Msg      { return controlMsg{apply} }
func (s controlShell) Leave()                            { s.m.leaveTop() }
func (s controlShell) Warn(text string)                  { s.m.warn(text) }
func (s controlShell) Note(text string)                  { s.m.info(text) }
func (s controlShell) WarnAbout(id, text string)         { s.m.warnAs(id, text) }
func (s controlShell) Settle(id string)                  { s.m.msgs.Settle(id) }
func (s controlShell) Fail(err error)                    { s.m.fail(err.Error()) }
func (s controlShell) DropForm()                         { s.m.dropForm() }
func (s controlShell) Problems(ps ...kittui.FormProblem) { s.m.set.form.problems(ps...) }

func (s controlShell) Back(list *kittui.List, msg tea.KeyPressMsg) { s.m.back(list, msg) }

func (s controlShell) ListView(list *kittui.List, width, height, y int) string {
	return s.m.listView(list, width, height, y)
}

func (s controlShell) CardsOver(list *kittui.List, cards []tuiparts.Card, width, height int, draw func(height int) string) string {
	return s.m.cardsOver(list, cards, width, height, draw)
}

func (s controlShell) ScrollPart(area *kittui.ScrollArea, lines []string, targets []kittui.Target, width, height, y int) string {
	return s.m.scrollPart(area, lines, targets, width, height, y)
}

// AreaOn leaves the area when it was switched off.
func (s controlShell) AreaOn(on bool) (left bool) {
	m := s.m
	m.ctl.on = on
	if !m.areaHidden(m.area) {
		return false
	}
	m.area, m.ov.from = areaOverview, ""
	return true
}

func (s controlShell) OpenForm(f *controlview.Form) {
	form := s.m.newSettingsForm(formControl, f.Title, f.Fields)
	if form != nil {
		form.ctl = f
		form.form.SetLead(f.Lead)
	}
	s.m.openForm(form)
}

func (s controlShell) Confirm(q controlview.Question, yes func() tea.Cmd) {
	m := s.m
	dialog, err := m.newDialog(kittui.DialogSpec{Title: q.Title, Question: q.Text, Consequence: q.Consequence, Details: q.Lead,
		Answers: []kittui.Answer{{Action: actYes, Label: q.Answer}, {Action: actNo, Label: textAnswerCancel}},
		Default: actNo, Keys: kittui.DialogKeys{Enter: actEnter}})
	if err != nil {
		s.Fail(err)
		return
	}
	m.modal = &modal{kind: modalAsk, screen: titleScreen(q.Title), dialog: dialog, yes: yes}
}

func (s controlShell) AskCommand(q controlview.Question, c controlview.Command) {
	s.m.askSudo(sudoAsk{title: q.Title, question: q.Text, consequence: q.Consequence, lead: q.Lead, args: c.Args,
		drop: func() { zeroAll(c.Secret) },
		run:  func() tea.Cmd { return s.RunCommand(c) }})
}

func (s controlShell) RunCommand(c controlview.Command) tea.Cmd {
	if c.Start != nil {
		c.Start()
	}
	return s.m.runHost(HostRequest{Args: c.Args, Secret: c.Secret, Live: c.Live}, c.Done)
}

func (s controlShell) Notice(title string, lines []kittui.DialogLine) { s.m.hostNotice(title, lines) }

func (s controlShell) Show(title kittui.TextID, question string, lines []kittui.DialogLine) {
	s.show(title, question, lines)
}

func (s controlShell) ShowText(title kittui.TextID, question string, lines []kittui.DialogLine, text string) {
	md := s.show(title, question, lines, kittui.Answer{Action: actCopy, Label: kittui.TextKeyCopy})
	if md == nil {
		return
	}
	md.on = map[kittui.ActionID]func() tea.Cmd{actCopy: func() tea.Cmd {
		s.m.modal = md // the text stays open
		return s.m.copied(text)
	}}
}

// show opens a message over the whole workspace; nil when it cannot be shown.
func (s controlShell) show(title kittui.TextID, question string, lines []kittui.DialogLine, more ...kittui.Answer) *modal {
	dialog, err := s.m.newDialog(kittui.DialogSpec{Title: title, Question: question, Notice: true,
		Details: lines, Answers: append(more, kittui.Answer{Action: actNo, Label: textAnswerClose}), Default: actNo,
		Keys: dialogScrollKeys()})
	if err != nil {
		s.Fail(err)
		return nil
	}
	s.m.modal = &modal{kind: modalAsk, screen: titleScreen(title), dialog: dialog, full: true}
	return s.m.modal
}

func (s controlShell) CommandFailed(title kittui.TextID, out []byte, err error) {
	s.m.stationFailed(title, out, err)
}

func (s controlShell) Problem(out []byte, err error) string { return s.m.sudoProblem(out, err) }

func (s controlShell) AfterCommand() tea.Cmd {
	return tea.Batch(s.m.loadSystem(true), s.m.afterHostChange())
}
