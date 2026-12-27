package tui

import (
	"context"
	"maps"
	"slices"
	"sync/atomic"
	"time"

	tea "charm.land/bubbletea/v2"

	kitdoctor "github.com/castrowithcee/qatlas-kit/doctor"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/hostrestore/guided"
)

// The steps without a command of the restore lead to the pages and questions that are there anyway: the forms of a
// target, the comparison, the regular backup, the doctor and the restart of the host.

// openGuideTarget opens the form of a target, set to a repository that exists.
func (m *Model) openGuideTarget() tea.Cmd {
	fields := append(backupNameKindFields(), backupToolField(), backupRepoField())
	fields[len(fields)-1].Value.Choice = bkRepoExisting
	f := m.newSettingsForm(formBackupTarget, textTitleBkTarget, fields)
	if f != nil {
		f.form.SetLead(textLeadGdTarget)
	}
	return m.openForm(f)
}

// guideTargetAdded goes on with the snapshots of a target that was set up on the page.
func (m *Model) guideTargetAdded(name string) tea.Cmd {
	return m.changeGuide(guideArgs(), func() tea.Cmd {
		if m.bk.guide.view.Snapshot != "" {
			return m.openGuideStep("")
		}
		_ = m.openGuideStep(guided.StepSnapshot)
		return m.readGuideSnapshots(name)
	})
}

// fillGuideSnapshots lists the targets to choose from, or the snapshots of the one chosen.
func (m *Model) fillGuideSnapshots() {
	s := &m.bk.guide.step
	columns := []kittui.Column{{Title: textColName}, {Title: textColBkRepo, Flex: true}}
	var items []kittui.ListItem
	if s.snaps != nil {
		columns = []kittui.Column{{Title: textColBkrSnapshot}, {Title: textColBkrHost, Flex: true}, {Title: textColBkrTime}, {Title: textColBkrSize}}
		for _, x := range s.snaps {
			items = append(items, kittui.ListItem{ID: kittui.ItemID(x.ID), Cells: []string{kittui.Escape(x.ID), kittui.Escape(x.Host), m.alertTime(x.Time), sizeCell(x.Bytes)}})
		}
	} else {
		for _, name := range slices.Sorted(maps.Keys(m.bk.st.Targets)) {
			items = append(items, kittui.ListItem{ID: kittui.ItemID(name), Cells: []string{kittui.Escape(name), kittui.Escape(m.bk.st.Targets[name].Repository())}})
		}
	}
	if l := m.newGuideList(kittui.ListSpec{Menu: true, Columns: columns}); l != nil {
		m.setGuideItems(l, items)
	}
}

// guideSnapshotMain reads the snapshots of the marked target, then takes the marked snapshot.
func (m *Model) guideSnapshotMain() guideMove {
	s := &m.bk.guide.step
	if s.list == nil {
		return guideMove{}
	}
	id, ok := s.list.Selected()
	switch {
	case s.snaps != nil && ok:
		return plainMove(textKeyGdTake, func() { m.askGuideStart(string(id)) })
	case s.snaps != nil:
		return guideMove{}
	case ok:
		return guideMove{textKeyGdSnaps, func() tea.Cmd { return m.readGuideSnapshots(string(id)) }}
	}
	return guideMove{textKeyGdBegin, func() tea.Cmd { return m.openGuideStep(guided.StepTarget) }}
}

// readGuideSnapshots reads the snapshots of a target.
func (m *Model) readGuideSnapshots(name string) tea.Cmd {
	s := &m.bk.guide.step
	gen := s.gen
	cmd := m.runGuide(targetSnapshotsArgs(name), func(r sudoRun) tea.Cmd {
		if s.gen != gen {
			return nil
		}
		s.loading = false
		rep, why := snapshotsReport(r)
		if why != "" {
			s.problem = why
			return nil
		}
		s.target, s.snaps, s.others = name, rep.Snapshots, rep.Others
		if s.snaps == nil {
			s.snaps = noSnapshots
		}
		m.fillGuideStep()
		return nil
	})
	if cmd != nil {
		s.loading, s.problem = true, ""
	}
	return cmd
}

// askGuideStart asks to restore this server from the snapshot. It notes the choice only.
func (m *Model) askGuideStart(snapshot string) {
	s, t := &m.bk.guide.step, m.text
	host, at := "", ""
	for _, x := range s.snaps {
		if x.ID == snapshot {
			host, at = kittui.Escape(x.Host), m.alertTime(x.Time)
		}
	}
	args := guideArgs("start", s.target, snapshot)
	m.askSudo(sudoAsk{title: textTitleGdStart, question: t.Lookup(textAskGdStart, kittui.Escape(snapshot), host, at), consequence: t.Lookup(textWhatGdStart), args: args,
		run: func() tea.Cmd { return m.changeGuide(args, m.goOnGuide) }})
}

// compareForGuide compares the snapshot of the restore with this server. Its sheet then offers to take the plan over.
func (m *Model) compareForGuide() tea.Cmd {
	g := &m.bk.guide
	target, snapshot, gen := g.view.Target, g.view.Snapshot, g.step.gen
	cmd := m.runGuide(compareArgs(target, snapshot), func(r sudoRun) tea.Cmd {
		if g.step.gen != gen {
			return nil
		}
		g.step.loading = false
		return m.showBackupCompare(target, snapshot)(r)
	})
	g.step.loading = cmd != nil
	return cmd
}

// comparesForGuide says that the comparison belongs to the page of the restore, which keeps the choice in its plan.
func (m *Model) comparesForGuide(v *compareView) bool {
	g := &m.bk.guide
	return m.guideShown() && g.open == guided.StepCompare && v.target == g.view.Target && v.snapshot == g.view.Snapshot
}

// takeGuidePlan keeps the choice in the plan where it differs from the preset, and goes on.
func (m *Model) takeGuidePlan(v *compareView) tea.Cmd {
	var more []string
	for _, p := range v.selectable() {
		if _, ok := guided.StepOf(p.ID); !ok {
			continue
		}
		switch preset := p.Selected == "yes"; {
		case preset && !v.chosen[p.ID]:
			more = append(more, "--skip="+p.ID)
		case !preset && v.chosen[p.ID]:
			more = append(more, "--add="+p.ID)
		}
	}
	return m.finishGuideStep(more...)
}

// askGuideOldOff asks the person to say that the old server is off.
func (m *Model) askGuideOldOff() {
	t := m.text
	m.askSudo(sudoAsk{title: textTitleGdOldOff, question: t.Lookup(textAskGdOldOff), consequence: t.Lookup(textWhatGdOldOff),
		args: guideArgs("done", string(guided.StepOldOff)), run: func() tea.Cmd { return m.finishGuideStep() }})
}

// askGuideReboot asks to restart the host and says how the restore goes on after it.
func (m *Model) askGuideReboot() tea.Cmd {
	m.askHost(hostAsk{id: hostchange.ActionHostReboot, danger: true, question: m.text.Lookup(textAskHostReboot),
		final: m.text.Lookup(textHostRebootFinal) + " " + m.text.Lookup(textGdRebootThen)}, nil)
	return nil
}

// guideCheck is what the last whole run of the doctor from the page found. The doctor runs off the event loop.
type guideCheck struct {
	found *atomic.Pointer[kitdoctor.Report]
}

func (c guideCheck) report() *kitdoctor.Report {
	if c.found == nil {
		return nil
	}
	return c.found.Load()
}

func (c guideCheck) clean() bool { r := c.report(); return r != nil && !r.HasError() }

// openGuideDoctor opens the doctor and watches its run of every check: only one without an error ends the step. A
// repair checks one finding again, so the run that counts is the next whole one.
func (m *Model) openGuideDoctor() tea.Cmd {
	check, found := m.dv.check, new(atomic.Pointer[kitdoctor.Report])
	if check == nil {
		return m.openDoctor("")
	}
	m.dv.check = func(ctx context.Context, ids ...string) (kitdoctor.Report, error) {
		if len(ids) == 0 {
			found.Store(nil)
		}
		r, err := check(ctx, ids...)
		if err == nil && len(ids) == 0 {
			found.Store(&r)
		}
		return r, err
	}
	cmd := m.openDoctor("")
	m.dv.check = check
	m.bk.guide.checked = guideCheck{found}
	return cmd
}

// maxServiceTries is how often the page asks for the host service, once a second.
const maxServiceTries = 60

// guideService is the wait for the host service, which the step of qhost restarts with the old state.
type guideService struct {
	waiting, failed bool
	tries, gen      int
}

type (
	guideServiceTick struct{ gen int }
	guideServiceMsg  struct {
		gen int
		err error
	}
)

// awaitHostService asks for the host service until it answers again, then reads what it tells.
func (m *Model) awaitHostService() tea.Cmd {
	s := &m.bk.guide.svc
	if m.bk.reg.src == nil {
		return nil
	}
	*s = guideService{waiting: true, gen: s.gen + 1}
	return m.askHostService()
}

func (m *Model) askHostService() tea.Cmd {
	src, ctx, gen := m.bk.reg.src, m.ctx, m.bk.guide.svc.gen
	return func() tea.Msg {
		_, err := src(ctx)
		return guideServiceMsg{gen: gen, err: err}
	}
}

func (t guideServiceTick) step(m *Model) tea.Cmd {
	if t.gen != m.bk.guide.svc.gen {
		return nil
	}
	return m.askHostService()
}

func (msg guideServiceMsg) step(m *Model) tea.Cmd {
	s := &m.bk.guide.svc
	switch {
	case msg.gen != s.gen || !s.waiting:
		return nil
	case msg.err == nil:
		s.waiting = false
		return tea.Batch(m.readBackupRegular(), m.reload())
	case s.tries >= maxServiceTries:
		s.waiting, s.failed = false, true
		return nil
	}
	s.tries++
	gen := s.gen
	return m.after(time.Second, func(time.Time) tea.Msg { return guideServiceTick{gen: gen} })
}
