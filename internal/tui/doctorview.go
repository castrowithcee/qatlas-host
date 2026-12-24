package tui

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"slices"

	tea "charm.land/bubbletea/v2"

	kitdoctor "github.com/castrowithcee/qatlas-kit/doctor"
	kitview "github.com/castrowithcee/qatlas-kit/doctor/doctorview"
	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// The findings view of the doctor comes from the kit. It covers the area it was opened from, as a container log
// does, and any change of the area closes it. A repair runs as the public command `qhost doctor --fix`, through
// sudo without root; the view asks for the confirmation first.

// DoctorRun runs the checks of the doctor: all of them, or only those named by ID.
type DoctorRun func(ctx context.Context, ids ...string) (kitdoctor.Report, error)

// actDoctor opens the findings view; it has no key of its own, the command line runs it.
const actDoctor = kitview.ActionOpen

// doctorFilter is the filter G puts on the findings of an outage of the deploy service.
const doctorFilter = "deploy"

// doctorRepairKey is the key of a repair. The kit's own default, F, is the key of fetching a folder.
const doctorRepairKey = "."

// doctorState is the findings view and where it shows.
type doctorState struct {
	check DoctorRun
	view  *kitview.View
	open  bool
	area  kittui.AreaID
	// cred carries the result of the password check of the repair under way to its executor.
	cred chan error
}

func doctorKeys() []kittui.Action {
	actions := kitview.Actions()
	actions[0].DefaultKeys = []string{doctorRepairKey}
	return actions
}

// textDoctorNone says that the interface has no way to run the checks.
const textDoctorNone kittui.TextID = "doctor.none"

func doctorEnglish() map[kittui.TextID]string {
	c := kitview.Catalog()[i18n.English]
	c[textDoctorNone] = "the checks of the doctor are not available in this interface"
	return c
}

func doctorGerman() map[kittui.TextID]string {
	c := kitview.Catalog()[i18n.German]
	c[textDoctorNone] = "die Prüfungen des Doctors sind in dieser Oberfläche nicht verfügbar"
	return c
}

// doctorShown reports whether the active area shows the findings view.
func (m *Model) doctorShown() bool { return m.dv.open && m.area == m.dv.area }

// doctorConfirming reports whether the question of a repair is open.
func (m *Model) doctorConfirming() bool { return m.doctorShown() && m.dv.view.Confirming() }

// coverInput is the input focus of a view that covers the area: a container log, the findings or a form of the
// Backups, the Security or the Control area, and of the pages with an input of their own.
func (m *Model) coverInput() (kittui.InputFocus, bool) {
	switch {
	case m.doctorShown():
		return m.dv.view.Input(), true
	case m.clogShown():
		return m.clog.view.Input(), true
	case (m.area == areaBackups || m.area == areaSecurity || m.area == areaControl) && m.set.form != nil:
		return m.formInput(), true
	case m.area == areaControl:
		return m.ctl.Input(), true
	case m.area == areaChanges:
		return m.changesPageInput(), true
	}
	return kittui.InputNavigation, false
}

// coverPane draws the view that covers the area: the findings or a container log.
func (m *Model) coverPane(width, height int) (string, bool) {
	switch {
	case m.doctorShown():
		return m.doctorPane(width, height), true
	case m.clogShown():
		return m.containerLogPane(width, height), true
	}
	return "", false
}

// openDoctor opens the findings and starts a run of every check. With filter the list shows the findings that
// match it. An open form asks first whether to discard its changes, as leaving the area does.
func (m *Model) openDoctor(filter string) tea.Cmd {
	if m.dv.check == nil {
		m.warn(m.text.Lookup(textDoctorNone))
		return nil
	}
	if m.formShown() {
		return m.leaveForm(func() tea.Cmd { m.dropForm(); return m.openDoctor(filter) })
	}
	view, err := kitview.New(kitview.Spec{Keys: kitview.Keys{List: listKeys(), Recheck: actReload,
		Repair: kitview.ActionRepair, Confirm: actYes, Cancel: actNo}, Check: m.dv.check, Repair: m.repairFinding}, m.pageKeys(), m.text)
	if err != nil {
		m.failure = m.text.Lookup(kittui.TextError, err.Error())
		return nil
	}
	m.dv.view, m.dv.open, m.dv.area = view, true, m.area
	m.setZone(kittui.ZoneRows)
	if filter != "" {
		view.Act(actSearch)
		view.Paste(filter)
		view.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	}
	return m.doctorCmd(view.Run())
}

// doctorMsg carries the message of a command of the view back to it.
type doctorMsg struct {
	view *kitview.View
	msg  tea.Msg
}

func (d doctorMsg) applyTo(*Model) { d.view.Handle(d.msg) }

// doctorCmd wraps a command of the view so that its message reaches the view.
func (m *Model) doctorCmd(cmd tea.Cmd) tea.Cmd {
	if cmd == nil {
		return nil
	}
	view := m.dv.view
	return func() tea.Msg { return doctorMsg{view: view, msg: cmd()} }
}

// doctorCall runs an input of the view and returns its command. Without root a confirmed repair runs
// `sudo -n`, so the password is asked on the terminal first, beside the repair, whose executor waits for the
// answer.
func (m *Model) doctorCall(call func() tea.Cmd) tea.Cmd {
	view := m.dv.view
	asked := view.Confirming()
	cmd := call()
	if !asked || view.Confirming() || !view.Busy() || cmd == nil || m.euid() == 0 {
		return m.doctorCmd(cmd)
	}
	cred := make(chan error, 1)
	m.dv.cred = cred
	check := m.runHost(HostRequest{Validate: true}, func(_ []byte, err error) tea.Cmd {
		if err != nil {
			err = sudoProblem(m.sudoProblem(nil, err))
		}
		cred <- err
		return nil
	})
	return tea.Batch(check, m.doctorCmd(cmd))
}

// doctorKey gives a key to the findings view while it is shown; taken is false for any other screen. The keys
// of the area below never act on it: what the view leaves is the help, the zone and area keys, and quit.
func (m *Model) doctorKey(msg tea.KeyPressMsg) (cmd tea.Cmd, taken bool) {
	if !m.doctorShown() || m.modal != nil {
		return nil, false
	}
	m.notice, m.result, m.keep = "", "", ""
	if cmd, handled := m.helpKey(msg); handled {
		return cmd, true
	}
	v := m.dv.view
	if m.focus() == kittui.ZoneRows || v.Confirming() {
		var handled bool
		cmd = m.doctorCall(func() tea.Cmd { c, h := v.Update(msg); handled = h; return c })
		if handled {
			return cmd, true
		}
	}
	focus := v.Input()
	id, ok := m.pageKeys().Match(msg, focus)
	if !ok {
		return nil, true
	}
	if cmd, handled := m.navKey(id, msg, focus); handled {
		return cmd, true
	}
	switch id {
	case actQuit, actForceQuit:
		return tea.Quit, true
	case actHelp:
		m.openHelp()
	case actBack:
		m.dv.open = false
	case actUp:
		m.setZone(kittui.ZoneTabs)
	}
	return nil, true
}

// doctorMouse gives a click or a wheel notch to the open question of a repair.
func (m *Model) doctorMouse(res kittui.MouseResult) tea.Cmd {
	if res.WheelSteps != 0 {
		m.dv.view.Wheel(res.WheelSteps)
		return nil
	}
	return m.doctorCall(func() tea.Cmd { c, _ := m.dv.view.Click(res); return c })
}

// doctorFooter is the key line of the findings; the keys of the view replace the reload key, which checks again.
func (m *Model) doctorFooter(common []kittui.Hint) []kittui.Hint {
	v := m.dv.view
	if v.Confirming() || v.Input() == kittui.InputText {
		return v.Hints()
	}
	common = slices.DeleteFunc(slices.Clone(common), func(h kittui.Hint) bool { return h.Action == actReload })
	return append(v.Hints(), common...)
}

// doctorPane draws the findings in the workspace and registers them for the mouse.
func (m *Model) doctorPane(width, height int) string {
	m.scrollNote = ""
	v := m.dv.view
	view, targets := v.View(m.styles, width, height)
	m.parts = append(m.parts, mousePart{rect: kittui.Rect{Width: width, Height: height}, targets: targets, scroll: v.Wheel,
		click: func(res kittui.MouseResult) tea.Cmd {
			return m.doctorCall(func() tea.Cmd { c, _ := v.Click(res); return c })
		}})
	return view
}

// doctorScreen draws the question of a repair over screen where it fits, else in the workspace with its keys in
// the footer.
func (m *Model) doctorScreen(screen string) (string, []kittui.Target) {
	v := m.dv.view
	spec := m.frameSpec()
	room := m.frame().Workspace(spec)
	if over, ts, ok := v.ModalOverlay(m.styles, screen, m.width, m.height, room); ok {
		return over, ts
	}
	spec.Footer, spec.Input, spec.Position = v.Hints(), kittui.InputNavigation, ""
	room = m.frame().Workspace(spec)
	body, targets := v.ModalView(m.styles, room.Width, room.Height)
	spec.Workspace = body
	view, frame := m.frame().Render(m.styles, spec)
	targets = kittui.OffsetTargets(targets, room.X, room.Y)
	for _, t := range frame {
		if t.Rect.Y >= room.Y+room.Height {
			targets = append(targets, t)
		}
	}
	return view, targets
}

// repairFinding is the executor of the view: it runs `qhost doctor --fix <finding>` as root, through sudo
// without root. It is called off the event loop, after the person confirmed the plan. The exit code 3 only
// says that findings of the severity error remain, which the view shows by checking again.
func (m *Model) repairFinding(ctx context.Context, f kitdoctor.Finding) error {
	if m.euid() != 0 {
		select {
		case err := <-m.dv.cred:
			if err != nil {
				return err
			}
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	args := []string{"doctor", "--fix", f.ID, "--confirm", "--yes", "--output", "json"}
	cmd, err := m.root.build(HostRequest{Args: args, EmptyInput: true})
	if err == nil && cmd == nil {
		err = errNoRunner
	}
	if err != nil {
		return sudoProblem(m.sudoProblem(nil, err))
	}
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	run := m.root.bg
	if run == nil {
		run = (*exec.Cmd).Run
	}
	if err = run(cmd); err == nil {
		return nil
	}
	err = &hostRunError{err: err, stderr: errOut.String(), noPrompt: true}
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 3 && out.Len() > 0 {
		return nil
	}
	return sudoProblem(m.sudoProblem(out.Bytes(), err))
}
