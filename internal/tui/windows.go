package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	kitview "github.com/castrowithcee/qatlas-kit/doctor/doctorview"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// windowDrawer draws what stands over the page, the frame and the toast as the window stack of the kit does. The input
// goes its own way, see press and pointer, so the stack is only drawn; the settings alone get theirs through it.
type windowDrawer struct {
	stack *kittui.WindowStack
	parts []any
	// menu is the open context menu of an entry, nil while none is.
	menu *kittui.ContextMenu
}

// openWindows are the parts over the page from the lowest to the uppermost.
func (m *Model) openWindows() []any {
	parts := m.paneParts()
	if m.modal != nil && !m.modal.sheet() {
		parts = append(parts, m.modal.dialog)
	}
	if lv := m.filteringLogView(); lv != nil {
		parts = append(parts, lv)
	}
	if m.helpOpen && m.msgs.window == nil {
		parts = append(parts, m.helpPart())
	}
	if m.navOpen() {
		parts = append(parts, m.pnav)
	}
	if m.doctorConfirming() {
		parts = append(parts, m.dv.view)
	}
	if m.msgs.window != nil {
		parts = append(parts, m.msgs.window)
		if m.helpOpen {
			parts = append(parts, m.helpPart())
		}
	}
	if m.cmdline != nil {
		parts = append(parts, m.cmdline)
	}
	if m.win.menu != nil && m.modal == nil {
		parts = append(parts, m.win.menu)
	}
	return parts
}

// drawScreen draws the frame of spec with everything that stands over it. windows says that something does; the
// targets are then those of the uppermost part alone.
func (m *Model) drawScreen(spec kittui.FrameSpec) (view string, targets []kittui.Target, windows bool) {
	frame := onPage(m, m.frame)
	if m.paneFills() {
		frame = m.frame()
	}
	stack, n, err := m.windowStack()
	if err != nil {
		view, targets = frame.Render(m.styles, spec)
		return view, targets, false
	}
	spec.Toast, spec.Now = m.msgs.Toast(), m.now()
	view, targets = stack.Draw(m.styles, frame, spec)
	return view, targets, n > 0
}

// paneFills reports whether the settings take the whole workspace, as the kit draws them where no window has room. Their
// actions then stand in the bar of the frame, which offers only what its keys know.
func (m *Model) paneFills() bool {
	const leastWidth, leastHeight = 60 + 4, 16 + 2
	return m.set.pane.open && (m.width < leastWidth || m.height < leastHeight)
}

// windowStack is the stack with what stands over the page now, n parts. It lasts as long as these do.
func (m *Model) windowStack() (stack *kittui.WindowStack, n int, err error) {
	d, parts := &m.win, m.openWindows()
	if d.stack == nil || !slices.Equal(d.parts, parts) {
		if stack, err = m.newWindows(parts); err != nil {
			return nil, 0, err
		}
		d.stack, d.parts = stack, parts
	}
	return d.stack, len(parts), nil
}

// newWindows is a stack with parts open. The help and the action overview stand in the bar of a part in the workspace
// where their keys act over it.
func (m *Model) newWindows(parts []any) (*kittui.WindowStack, error) {
	spec := kittui.WindowStackSpec{ForceQuit: actForceQuit, OnForceQuit: m.quit, Back: actBack}
	if n := len(parts); n > 0 {
		switch parts[n-1].(type) {
		case *kittui.Dialog, *kittui.InboxView:
			spec.Help, spec.Overview = actHelp, overviewKeys()
			spec.NewHelp = func(...string) *kittui.Help { return nil }
		case *kittui.Settings, *kittui.Form:
			m.paneStack(&spec)
		}
	}
	stack, err := kittui.NewWindowStack(spec, m.pageKeys(), m.text)
	if err != nil {
		return nil, err
	}
	for _, part := range parts {
		switch p := part.(type) {
		case *kittui.Dialog:
			if m.modal.full {
				stack.Open(tuiparts.WholeDialog{Dialog: p}, nil)
				continue
			}
			stack.Open(p, nil)
		case *kittui.Settings:
			stack.OpenSettings(p, m.paneAnswer).OnMenu(m.paneMenu)
		case *kittui.Form:
			stack.Open(p, m.paneFormAnswer)
		case *kittui.LogView:
			stack.OpenLogFilter(p, func(kittui.LogFilter) tea.Cmd { return nil })
		case *kittui.PathNav:
			stack.OpenPathNav(p, func(kittui.PathChoice) tea.Cmd { return nil })
		case *kitview.View:
			stack.Open(repairQuestion{view: p}, nil)
		case *kittui.CommandLine:
			stack.OpenCommandLine(p, func(kittui.Command) tea.Cmd { return nil })
		case kittui.Modal:
			stack.Open(p, nil)
		}
	}
	return stack, nil
}

// repairQuestion is the question of a repair in the findings view, as a window that is only drawn.
type repairQuestion struct {
	kittui.Modal
	view *kitview.View
}

func (q repairQuestion) Overlay(styles kittui.Styles, screen string, width, height int, room kittui.Rect) (string, []kittui.Target, bool) {
	return q.view.ModalOverlay(styles, screen, width, height, room)
}

func (q repairQuestion) View(styles kittui.Styles, width, height int) (string, []kittui.Target) {
	return q.view.ModalView(styles, width, height)
}

func (q repairQuestion) Hints() []kittui.Hint { return q.view.Hints() }
