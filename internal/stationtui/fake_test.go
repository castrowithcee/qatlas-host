package stationtui

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/tuitest"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
	"github.com/castrowithcee/qatlas-kit/vault"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/usage"
	"github.com/castrowithcee/qatlas-host/internal/testwait"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

const (
	passphrase  = "an invented passphrase"
	recoveryKey = "an invented recovery key"
)

var clock = time.Date(2026, 10, 28, 10, 0, 0, 0, time.UTC)

// fakeStation is an open station of invented hosts. It opens with passphrase and answers at once.
type fakeStation struct {
	pass     string
	hosts    []control.HostEntry
	open     []control.StationProposal
	reads    int
	closed   bool
	commands [][]string
	proposed []control.ControlProposeArgs
	// permits says the hosts permit the restart of services, updates and every action on the stack shop without an
	// approval; without it they are of an earlier release, which knows no stack permissions.
	permits bool
	// continued counts the steps of the fake move asked for.
	continued int
}

func (s *fakeStation) Create(pass string) (string, error) { s.pass = pass; return recoveryKey, nil }

func (s *fakeStation) Unlock(pass string) error {
	if pass != s.pass {
		return vault.ErrWrongPassphrase
	}
	return nil
}

func (s *fakeStation) EnsureRecoveryKey() (string, error) { return "", nil }

func (s *fakeStation) ChangePassphrase(current, next string) error {
	if err := s.Unlock(current); err != nil {
		return err
	}
	s.pass = next
	return nil
}

func (s *fakeStation) ResetPassphrase(key, next string) error {
	if key != recoveryKey {
		return vault.ErrWrongRecoveryKey
	}
	s.pass = next
	return nil
}

func (s *fakeStation) Poll()  {}
func (s *fakeStation) Close() { s.closed = true }

func (s *fakeStation) ControlHosts(context.Context, bool) (control.HostsResult, error) {
	s.reads++
	return control.HostsResult{AreaOn: true, Hosts: slices.Clone(s.hosts)}, nil
}

func (s *fakeStation) ControlProposals(context.Context, string) (res control.ControlProposalsResult, err error) {
	res.Proposals = slices.Clone(s.open)
	return res, nil
}

func (s *fakeStation) ControlPropose(_ context.Context, a control.ControlProposeArgs) (control.StationProposal, error) {
	s.proposed = append(s.proposed, a)
	return s.open[0], nil
}

func (s *fakeStation) ControlWithdraw(context.Context, control.ControlWithdrawArgs) (control.StationProposal, error) {
	return s.open[0], nil
}

func (s *fakeStation) ControlPermissions(context.Context, string) (control.StationPermissionsResult, error) {
	if !s.permits {
		return control.StationPermissionsResult{}, nil
	}
	return control.StationPermissionsResult{Groups: []control.StationPermission{{Group: "services", Actions: []string{"service.restart"}},
		{Group: "updates", Actions: []string{"packages.upgrade", "packages.upgrade-security"}}}}, nil
}

func (s *fakeStation) ControlStationKey(context.Context, string) (control.ControlStationKeyResult, error) {
	return control.ControlStationKeyResult{KeyFingerprint: "SHA256:" + strings.Repeat("Zy9", 14) + "Z"}, nil
}

func (s *fakeStation) ControlStackAllowed(context.Context, string) (control.StationStackAllowedResult, error) {
	if !s.permits {
		return control.StationStackAllowedResult{}, &control.Error{Code: control.CodeCoupledUnsupported, Message: "unsupported"}
	}
	return control.StationStackAllowedResult{Stacks: []control.StationStackAllowed{{Engine: control.EngineSystem, Stack: "shop",
		Actions: control.GrantActions, Containers: []string{"shop-app-1"}}}}, nil
}

func (s *fakeStation) ControlStackOrders(context.Context, string) (control.StationStackOrdersResult, error) {
	return control.StationStackOrdersResult{}, nil
}

func (s *fakeStation) ControlOrders(context.Context, string) (control.StationOrdersResult, error) {
	return control.StationOrdersResult{Orders: []control.StationOrder{{Number: strings.Repeat("a", 32), Action: "service.restart",
		Args: []string{"demo-app.service"}, State: control.StationOrderDone, Started: clock}}}, nil
}

func (s *fakeStation) Command(args []string, _ []byte) ([]byte, error) {
	s.commands = append(s.commands, args)
	switch args[1] {
	case "rekey":
		return json.Marshal(control.RekeyResult{Hosts: []control.RekeyHost{{Name: "web.example.org", Swapped: true}}})
	case "device":
		return deviceAnswer(args)
	case "backup-keys":
		return json.Marshal(control.ControlBackupKeysResult{})
	}
	return []byte("{}"), nil
}

// demoStation holds one host with everything a host reports, one whose key changed and one not asked yet.
func demoStation() *fakeStation {
	entry := func(name string) control.HostEntry {
		return control.HostEntry{Name: name, Address: name, Port: 22, KeyType: "ssh-ed25519", Fingerprint: "SHA256:" + strings.Repeat("Ab1", 14) + "A",
			StationID: "office", Role: control.StationRolePropose, PairedAt: clock.AddDate(0, 0, -8), State: control.HostNotChecked}
	}
	up, bad, fresh := entry("web.example.org"), entry("db.example.org"), entry("new.example.org")
	up.State, up.CheckedAt, up.Group = control.HostReachable, &clock, "Family"
	up.Version = control.HostReading[string]{Available: true, Value: "v1.4.0"}
	cpu := 12.0
	up.Usage = control.HostReading[control.HostUsageResult]{Available: true, Value: usage.Usage{CPUPercent: &cpu, Cores: 4,
		Memory: &usage.Memory{TotalBytes: 8 << 30, UsedBytes: 2 << 30, AvailableBytes: 6 << 30}}}
	up.OpenUpdates = control.HostReading[control.HostUpdatesResult]{Available: true, Value: control.HostUpdatesResult{Supported: true, Open: 7}}
	up.Stacks = control.HostReading[control.HostStacks]{Available: true, Value: control.HostStacks{Stacks: []control.StationStack{
		{Name: "shop", Engine: control.EngineSystem, State: "running", Versions: []control.StationStackVersion{{Variable: "APP_VERSION", Version: "1.2.0", Update: "1.3.0"}}}}}}
	up.BackupKeys = control.HostReading[control.HostBackupKeys]{Available: true, Value: control.HostBackupKeys{Kept: true,
		Targets: []control.HostBackupKey{{Target: "store", KeptAt: &clock}}}}
	bad.State, bad.Reason, bad.CheckedAt = control.HostUnreachable, "host-key", &clock
	return &fakeStation{pass: passphrase, hosts: []control.HostEntry{up, bad, fresh},
		open: []control.StationProposal{{ID: "hp-1", State: control.ProposalOpen, Action: "packages.upgrade", Submitted: clock}}}
}

// testConfig is a program on dir with st behind it; a nil st takes the real station.
func testConfig(t testing.TB, env tuitest.Env, dir string, st *fakeStation) config {
	t.Helper()
	schema, err := PrefsSchema()
	if err != nil {
		t.Fatal(err)
	}
	prefs := tuiparts.DefaultPrefs(schema)
	prefs.Language, prefs.MouseEnabled, prefs.RightClick = uiprefs.LanguageEnglish, true, true
	if env.Language == i18n.German {
		prefs.Language = uiprefs.LanguageGerman
	}
	c := config{Options: Options{Dir: dir, Version: "v0.0.0", OffersHost: true, Prefs: prefs, SavePrefs: func(uiprefs.Prefs) error { return nil }},
		ctx: t.Context(), profile: env.ColorProfile(), charset: kittui.CharsetUnicode, loc: time.UTC, now: func() time.Time { return clock }}
	// The timer of a move would only make a screen wait.
	c.after = func(time.Duration, func(time.Time) tea.Msg) tea.Cmd { return nil }
	c.pulse = c.after
	if st != nil {
		c.newStation = func(context.Context, string) (keeper, source, error) { return st, st, nil }
	}
	return c
}

// start runs a program of c.
func start(t testing.TB, env tuitest.Env, c config) *tuitest.Program {
	t.Helper()
	m, err := newModel(c)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.close)
	return tuitest.Start(t, m, env, tuitest.Options{Timeout: testwait.Scale(20 * time.Second),
		Mouse: func(m tea.Model) *kittui.MouseMap { return m.(*model).mouse },
		Keys:  func(m tea.Model) *kittui.Keymap { return m.(*model).pageKeys() },
		Hints: func(m tea.Model) []kittui.Hint {
			if top, ok := m.(*model).windows.Top().(interface{ Hints() []kittui.Hint }); ok {
				return top.Hints()
			}
			return m.(*model).footerHints()
		},
		Input: func(m tea.Model) kittui.InputFocus {
			if top, ok := m.(*model).windows.Top().(interface{ Input() kittui.InputFocus }); ok {
				return top.Input()
			}
			return m.(*model).input()
		},
		Look:  func(m tea.Model) string { return m.(*model).prefs.Theme + " " + m.(*model).prefs.Language },
		State: stateOf,
		Overview: func(m tea.Model) *kittui.ActionOverview {
			o, _ := m.(*model).windows.Top().(*kittui.ActionOverview)
			return o
		}})
}

// stateOf is the screen and the values of an open form, which do not fit into the smallest terminal.
func stateOf(tm tea.Model) string {
	m := tm.(*model)
	if f, ok := m.windows.Top().(*kittui.Form); ok {
		return m.screen + fmt.Sprint(f.Values(), f.Focused())
	}
	return m.screen
}

// paste fills the field with the focus and moves to the next, for every text.
func paste(p *tuitest.Program, texts ...string) {
	for _, text := range texts {
		p.Send(tea.PasteMsg{Content: text})
		p.Press("tab")
	}
}

var english = tuitest.Env{Language: i18n.English, Width: 160, Height: 50, Environ: []string{"TERM=xterm-256color"}}

// The moves of the fake are one invented move of one stack that waits for an approval.
func (s *fakeStation) fakeMove() control.ControlMove {
	return control.ControlMove{ID: "mv-0123456789abcdef", State: control.MoveRunning, Source: "web.example.org", Target: "spare.example.org",
		Started: clock, Stacks: []control.ControlMoveProgress{{ControlMoveStack: control.ControlMoveStack{Stack: "shop", SourceEngine: "system"},
			Step: control.MoveStepApproveExport, Fingerprint: "SHA256:demo"}}}
}

func (s *fakeStation) ControlMovePreview(context.Context, control.ControlMovePreviewArgs) (control.ControlMovePreview, error) {
	return control.ControlMovePreview{}, nil
}

func (s *fakeStation) ControlMoveStart(context.Context, control.ControlMovePreviewArgs) (control.ControlMove, error) {
	return s.fakeMove(), nil
}

func (s *fakeStation) ControlMoveList(context.Context) (control.ControlMoveList, error) {
	return control.ControlMoveList{Moves: []control.ControlMove{s.fakeMove()}}, nil
}

func (s *fakeStation) ControlMoveShow(context.Context, string) (control.ControlMove, error) {
	return s.fakeMove(), nil
}

func (s *fakeStation) ControlMoveContinue(context.Context, string) (control.ControlMove, error) {
	s.continued++
	return s.fakeMove(), nil
}

func (s *fakeStation) ControlMoveCancel(context.Context, string) (control.ControlMove, error) {
	return s.fakeMove(), nil
}

// ControlProposeProfile answers for every host as one that takes the profile.
func (s *fakeStation) ControlProposeProfile(_ context.Context, a control.ProfileProposeArgs) (res control.ProfileProposeResult, err error) {
	for _, name := range a.Hosts {
		h := control.ProfileHost{Name: name, State: control.ProfileHostReady}
		if a.Confirm {
			h.State, h.ID = control.ProfileHostSubmitted, "hp-2"
		}
		res.Hosts = append(res.Hosts, h)
	}
	return res, nil
}
