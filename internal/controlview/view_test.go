package controlview

import (
	"context"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

const demoHost = "web.example.org"

// fakeStation answers with one invented host that lets this station propose.
type fakeStation struct {
	Proposer
	proposals []control.StationProposal
	err       error
}

func (*fakeStation) ControlHosts(context.Context, bool) (control.HostsResult, error) {
	return control.HostsResult{AreaOn: true, Hosts: []control.HostEntry{{Name: demoHost, Role: control.StationRolePropose}}}, nil
}

func (f *fakeStation) ControlProposals(context.Context, string) (res control.ControlProposalsResult, err error) {
	res.Proposals = f.proposals
	return res, f.err
}

// testShell keeps the note and runs what is delivered at once.
type testShell struct {
	Shell
	text   kittui.Translator
	source *fakeStation
	note   string
	notice int
}

type applied struct{ apply func() }

func (s *testShell) Text() kittui.Translator            { return s.text }
func (s *testShell) Loc() *time.Location                { return time.UTC }
func (s *testShell) Now() time.Time                     { return time.Date(2026, 10, 28, 10, 0, 0, 0, time.UTC) }
func (s *testShell) Ctx() context.Context               { return context.Background() }
func (s *testShell) Source() Reader                     { return s.source }
func (s *testShell) Deliver(apply func()) tea.Msg       { return applied{apply} }
func (s *testShell) AreaOn(bool) bool                   { return false }
func (s *testShell) Note(text string)                   { s.note = text }
func (s *testShell) Warn(text string)                   { s.note = text }
func (s *testShell) WarnAbout(_, text string)           { s.note = text }
func (s *testShell) Settle(string)                      {}
func (s *testShell) Notice(string, []kittui.DialogLine) { s.notice++ }
func (s *testShell) ScrollNote(string)                  {}

// run runs the commands down to their end.
func run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	switch msg := cmd().(type) {
	case applied:
		msg.apply()
	case tea.BatchMsg:
		for _, c := range msg {
			run(c)
		}
	}
}

func newView(t *testing.T, lang i18n.Lang) *View {
	t.Helper()
	keys, err := kittui.NewKeymap(append(append(tuiparts.CommonActions(), OwnKeys()...), SharedKeys()...), kittui.CharsetUnicode)
	if err != nil {
		t.Fatal(err)
	}
	catalogs := i18n.Catalogs[kittui.TextID]{}
	for _, l := range []i18n.Lang{i18n.English, i18n.German} {
		catalogs[l] = Texts(l)
		for id, text := range tuiparts.Texts(l) {
			catalogs[l][id] = text
		}
	}
	text, err := kittui.NewTranslator(lang, catalogs, keys)
	if err != nil {
		t.Fatal(err)
	}
	m := New(&testShell{text: text, source: &fakeStation{proposals: []control.StationProposal{{ID: "hp-1", State: control.ProposalOpen}}}})
	if err := m.Build(keys, text); err != nil {
		t.Fatal(err)
	}
	run(m.Read(false))
	return m
}

// openView opens the host whose view reads the proposals.
func openView(t *testing.T) (*View, *testShell) {
	t.Helper()
	m := newView(t, i18n.English)
	run(m.openHost(kittui.ItemID(demoHost)))
	if !m.Open() || len(m.props.list) != 1 {
		t.Fatalf("the view did not open with its proposals: %+v", m.props)
	}
	return m, m.Shell.(*testShell)
}

func TestControlReadingTexts(t *testing.T) {
	m := newView(t, i18n.English)
	fin := time.Date(2026, 10, 28, 3, 5, 0, 0, time.UTC)
	for name, tc := range map[string]struct {
		b    control.StationBackupResult
		want string
	}{
		"off":        {control.StationBackupResult{}, "off"},
		"none":       {control.StationBackupResult{Enabled: true}, "none yet"},
		"failed":     {control.StationBackupResult{Enabled: true, Last: &control.StationBackupLast{Finished: fin, Result: control.StationBackupFailed}}, "2026-10-28 failed"},
		"incomplete": {control.StationBackupResult{Enabled: true, Last: &control.StationBackupLast{Finished: fin, Result: control.StationBackupIncomplete}}, "2026-10-28 incomplete"},
		"stale":      {control.StationBackupResult{Enabled: true, Notice: control.BackupNoticeStale, Last: &control.StationBackupLast{Finished: fin, Result: control.StationBackupOK}}, "2026-10-28 ok, too old"},
	} {
		if got := m.backupText(tc.b, "2006-01-02"); got != tc.want {
			t.Errorf("%s: %q, want %q", name, got, tc.want)
		}
	}
	for want, u := range map[string]control.HostUpdatesResult{
		"unsupported": {},
		"0":           {Supported: true},
		"3":           {Supported: true, Open: 3},
		"3, restart":  {Supported: true, Open: 3, RebootRequired: true},
	} {
		if got := m.updatesText(u); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}

func TestControlOlderHostShowsBackupAndUpdatesNotAvailable(t *testing.T) {
	m := newView(t, i18n.English)
	if m.backupCell(control.HostEntry{}) != "not available" || m.updatesCell(control.HostEntry{}) != "not available" {
		t.Fatal("an older host is not shown as not available")
	}
}

// ctlCodes are every code of the commands about the proposals on a coupled host.
var ctlCodes = []string{control.CodeControlAreaOff, control.CodeNotCoupled, control.CodeCoupledReadOnly, control.CodeCoupledUnreachable,
	control.CodeCoupledRejected, control.CodeCoupledWaiting, control.CodeCoupledTimeout, control.CodeCoupledInvalid, control.CodeCoupledUnsupported,
	control.CodeCoupledRefused, control.CodeCoupledUnclear, control.CodeHostKeyMismatch}

func TestControlEveryCodeHasATextAndANextStepInBothLanguages(t *testing.T) {
	for _, lang := range []i18n.Lang{i18n.English, i18n.German} {
		m := newView(t, lang)
		for _, code := range ctlCodes {
			why, next := m.ctlFailure(&control.Error{Code: code, Message: "host said so"})
			if why == "" || next == "" || strings.Contains(why+next, "%!") || strings.Contains(why+next, "{") {
				t.Errorf("%s %s: why %q next %q", lang, code, why, next)
			}
		}
	}
	m := newView(t, i18n.English)
	_, next := m.ctlFailure(&control.Error{Code: control.CodeCoupledUnclear})
	if !strings.Contains(next, "list") || !strings.Contains(next, "never sent again by itself") {
		t.Fatalf("unclear points to %q", next)
	}
}

func TestControlAnswersOfAClosedOrChangedViewAreDropped(t *testing.T) {
	m, shell := openView(t)
	gen := m.props.gen
	m.Close()
	ctlPropListMsg{gen: gen, host: demoHost}.applyTo(m)
	ctlSentMsg{ctlPropListMsg: ctlPropListMsg{gen: gen, host: demoHost}}.applyTo(m)
	if shell.notice != 0 || m.props.read || m.props.list != nil {
		t.Fatalf("an answer of a closed view was taken: %+v", m.props)
	}
	ctlSentMsg{ctlPropListMsg: ctlPropListMsg{gen: gen, host: demoHost}, err: &control.Error{Code: control.CodeCoupledUnclear}}.applyTo(m)
	if shell.notice != 0 || !strings.Contains(shell.note, demoHost) || !strings.Contains(shell.note, "may have arrived") {
		t.Fatalf("the result of a proposal is lost after the view closed: %q", shell.note)
	}
	run(m.openHost(kittui.ItemID(demoHost)))
	ctlPropListMsg{gen: gen, host: demoHost}.applyTo(m)
	if len(m.props.list) != 1 {
		t.Fatal("an answer of an earlier view replaced the list")
	}
}

func TestControlProposalListIsNotStartedTwice(t *testing.T) {
	m, _ := openView(t)
	m.props.reading = true
	if cmd := m.readProposals(); cmd != nil {
		t.Fatal("a second read started while one is under way")
	}
}
