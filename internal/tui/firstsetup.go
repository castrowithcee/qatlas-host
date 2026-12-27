package tui

import (
	"context"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/firstsetup"
	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// The page First setup of Security leads through the first setup of a host one step at a time: it reads which steps
// are done, shows the next one and runs it as root actions with the usual question. Only `qhost setup` wires it, as
// root. In the session of root it stops before the first step that must run from the administrator's own login,
// waits for a new SSH login of the administrator and then sends the person there, where the same page continues.

const secSetup securityPage = "setup"

// FirstSetup is what the first setup reads on the host. The interface runs as root when it is set.
type FirstSetup struct {
	Detect func(ctx context.Context) (firstsetup.State, error)
	// RootKeys lists the keys of root the administrator may take over.
	RootKeys func() ([]hostchange.Key, error)
	// NewSession reports a login of the user with the UID that began after since.
	NewSession func(uid int, since time.Time) (bool, error)
	// LoginPort is the port this SSH login came in on; nil or an error is unknown.
	LoginPort func() (int, error)
	// SuggestPort is the port the form for a new SSH port offers; 0 offers none.
	SuggestPort func() int
	// ActingUID is the user behind sudo; 0 is the session of root itself.
	ActingUID int
	// SetArea writes the choice for a purpose area as 'sudo qhost area on|off' does; nil leaves the step without it.
	SetArea func(area string, on bool) error
	// OpenPorts lists the ports ufw opens for everyone, as "443/tcp", and says whether firewall.open can keep its list
	// of open ports here; nil reads none.
	OpenPorts func() (open []string, list bool)
	// File is a setup file given with --file. The page takes it over at the start and overwrites it once it is planned
	// or cannot be used in this login.
	File []byte
}

// setupState is what the page read and where the wait for a new login stands.
type setupState struct {
	src     *FirstSetup
	st      firstsetup.State
	read    bool
	reading bool
	err     string
	login   int
	// since is when the wait for a new login of the administrator began; zero while none runs.
	since  time.Time
	tested bool
	keys   []hostchange.Key
	// skipped are the optional steps the person left for later; sched is the schedule the updates step runs in.
	skipped map[firstsetup.Step]bool
	sched   ScheduleInfo
	// ports and noPortList are what OpenPorts read.
	ports      []string
	noPortList bool
	// file is a setup file that waits: given with --file, or pasted while the password of a new administrator is asked.
	file []byte
	// fromFile says a setup file ran in this session; fileOpen is what it left open.
	fromFile bool
	// profile says that setup was a shipped profile, not a file, so the texts name it so.
	profile  bool
	fileOpen []firstsetup.OpenPoint
	scroll   *kittui.ScrollArea
}

type setupPhase int

const (
	setupOff             setupPhase = iota // not started by qhost setup
	setupReading                           // the host is being read
	setupFailed                            // the host could not be read
	setupAdmin                             // the administrator is missing or incomplete
	setupWait                              // the session of root waits for a new login of the administrator
	setupContinue                          // the login worked; the rest runs from it
	setupStep                              // the next step can run here
	setupPortLogin                         // the move of the port goes on from a login through the new port
	setupPortConfirm                       // this login came through the new port, whose move waits for its confirmation
	setupFirewallConfirm                   // ufw is on and waits for its confirmation from a new login
	setupOffer                             // an optional step is offered
	setupDone                              // every step is done or skipped
	setupUnfinished                        // a change of the port or the firewall does not stand and waits to be taken back
)

// startFirstSetup opens the page as the start of the interface.
func (m *Model) startFirstSetup(src *FirstSetup) {
	if src == nil {
		return
	}
	m.sec.setup.src = src
	m.sec.setup.file, src.File = src.File, nil
	m.area, m.sec.page = areaSecurity, secSetup
	m.setZone(kittui.ZoneRows)
}

// fsNext is the phase of the setup and the actions of the step it offers.
func (m *Model) fsNext() (setupPhase, []firstsetup.Action) {
	s := &m.sec.setup
	switch {
	case s.src == nil:
		return setupOff, nil
	case s.err != "":
		return setupFailed, nil
	case !s.read:
		return setupReading, nil
	case !s.st.Done(firstsetup.StepAdmin):
		return setupAdmin, nil
	}
	acts, _ := s.st.Plan(firstsetup.Input{})
	if len(acts) > 0 {
		return m.fsRequiredPhase(stepActions(acts))
	}
	return m.fsLaterPhase()
}

// fsRequiredPhase is the phase of the next required step or the end of a move of the port, by where it must run.
func (m *Model) fsRequiredPhase(acts []firstsetup.Action) (setupPhase, []firstsetup.Action) {
	s := &m.sec.setup
	root := s.src.ActingUID == 0
	switch {
	case acts[0].FromAdmin && root && s.tested:
		return setupContinue, acts
	case acts[0].FromAdmin && root:
		return setupWait, acts
	case acts[0].FromPort != 0 && acts[0].FromPort != s.login:
		return setupPortLogin, acts
	}
	return setupStep, acts
}

// fsLaterPhase is the phase once no required step is left: a change that waits for its confirmation, the optional
// step offered, or the end.
func (m *Model) fsLaterPhase() (setupPhase, []firstsetup.Action) {
	s := &m.sec.setup
	if !m.fsTakenBackAt().IsZero() {
		return setupUnfinished, nil
	}
	if s.st.Port == firstsetup.PortTrial {
		if s.login == s.st.NewPort {
			return setupPortConfirm, nil
		}
		return setupPortLogin, nil
	}
	if s.st.FirewallTrial != "" {
		return setupFirewallConfirm, nil
	}
	if step, ok := s.st.NextOptional(s.skipped); ok {
		return setupOffer, m.fsOffer(step)
	}
	return setupDone, nil
}

// fsTakenBackAt is when the host takes back the change of the setup that does not stand; zero when there is none.
func (m *Model) fsTakenBackAt() time.Time {
	if at := m.sec.setup.st.PortUnfinished; !at.IsZero() {
		return at
	}
	return m.sec.setup.st.FirewallUnfinished
}

// stepActions are the leading actions of one step.
func stepActions(acts []firstsetup.Action) []firstsetup.Action {
	n := 1
	for n < len(acts) && acts[n].Step == acts[0].Step {
		n++
	}
	return acts[:n]
}

// setupReadMsg delivers what the host told.
type setupReadMsg struct {
	st         firstsetup.State
	err        error
	login      int
	sched      ScheduleInfo
	ports      []string
	noPortList bool
}

// readFirstSetup reads the host again.
func (m *Model) readFirstSetup() tea.Cmd {
	s := &m.sec.setup
	if s.src == nil || s.reading {
		return nil
	}
	s.reading = true
	src, ctx, backend := s.src, m.ctx, m.backend
	return func() tea.Msg {
		st, err := src.Detect(ctx)
		login := 0
		if src.LoginPort != nil {
			login, _ = src.LoginPort()
		}
		msg := setupReadMsg{st: st, err: err, login: login}
		if src.OpenPorts != nil {
			var list bool
			msg.ports, list = src.OpenPorts()
			msg.noPortList = !list
		}
		if backend != nil {
			msg.sched = readSchedule(ctx, backend)
		}
		return msg
	}
}

func (msg setupReadMsg) step(m *Model) tea.Cmd {
	s := &m.sec.setup
	s.reading, s.err = false, ""
	if msg.err != nil {
		s.err = msg.err.Error()
		s.dropFile()
		return nil
	}
	s.st, s.read, s.login, s.sched, s.ports, s.noPortList = msg.st, true, msg.login, msg.sched, msg.ports, msg.noPortList
	if cmd := m.fsTakeFile(); cmd != nil {
		return cmd
	}
	if p, _ := m.fsNext(); p != setupWait || !s.since.IsZero() {
		return nil
	}
	s.since = m.now()
	return m.fsTick()
}

// setupTickMsg asks to look for the new login again; setupSessionMsg tells what was found.
type (
	setupTickMsg    struct{}
	setupSessionMsg struct {
		found bool
		err   error
	}
)

func (m *Model) fsTick() tea.Cmd {
	return m.after(time.Second, func(time.Time) tea.Msg { return setupTickMsg{} })
}

func (setupTickMsg) step(m *Model) tea.Cmd {
	s := &m.sec.setup
	if p, _ := m.fsNext(); p != setupWait {
		s.since = time.Time{}
		return nil
	}
	i := slices.IndexFunc(s.st.Users, func(u hostadmin.User) bool { return u.Name == s.st.Admin })
	if i < 0 {
		return m.fsTick()
	}
	src, uid, since := s.src, s.st.Users[i].UID, s.since
	return func() tea.Msg {
		found, err := src.NewSession(uid, since)
		return setupSessionMsg{found: found, err: err}
	}
}

func (msg setupSessionMsg) step(m *Model) tea.Cmd {
	s := &m.sec.setup
	if msg.err != nil {
		m.failAs("setup.session", msg.err.Error())
	}
	if msg.found {
		m.msgs.Settle("setup.session")
		s.tested, s.since = true, time.Time{}
		return nil
	}
	return m.fsTick()
}
