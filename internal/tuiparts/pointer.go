package tuiparts

import (
	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// Pointer is the highlight and the tooltip of the pointer over the screen drawn last. The zero value is ready.
type Pointer struct {
	Hover kittui.Hover
	Tip   kittui.Tooltip

	// base is the screen without either, screen the one the person sees; quiet says that the last message changed
	// nothing but these two, so the screen is not built again.
	base, screen string
	quiet        bool
	mouse        *kittui.MouseMap
	styles       kittui.Styles
	spec         kittui.TooltipSpec
}

// Frame takes the newly drawn screen base and its map.
func (p *Pointer) Frame(styles kittui.Styles, base string, mouse *kittui.MouseMap, spec kittui.TooltipSpec) {
	p.styles, p.base, p.mouse, p.spec = styles, base, mouse, spec
	p.quiet = false
	p.draw()
}

func (p *Pointer) draw() {
	p.screen = p.Tip.Draw(p.styles, p.Hover.Draw(p.styles, p.base, p.mouse), p.mouse, p.spec)
}

// Screen is the screen to show.
func (p *Pointer) Screen() string { return p.screen }

// Quiet reports whether the screen of the last message only needed Screen.
func (p *Pointer) Quiet() bool { return p.quiet }

// Update reads every message before the application does. quiet is true for a motion without a button and for the
// time of a tooltip: the application hands such a message to nothing else, so it is no input and builds no screen.
func (p *Pointer) Update(msg tea.Msg) (quiet bool, cmd tea.Cmd) {
	cmd, tip := p.Tip.Update(p.mouse, msg)
	var bare, hover bool
	if event, ok := msg.(tea.MouseMsg); ok {
		bare, hover = p.Hover.Move(p.mouse, event)
	}
	_, tick := msg.(kittui.TooltipTick)
	p.quiet = bare || tick
	if p.quiet && (tip || hover) {
		p.draw()
	}
	return p.quiet, cmd
}
