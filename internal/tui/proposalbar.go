package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// proposalBarActions are the actions that decide the open proposal and can be done now, in the order of the
// bar: approve first, then reject, then the expiry of a grant. They come from the same checks as the footer.
func (m *Model) proposalBarActions() []kittui.BarAction {
	var bar []kittui.BarAction
	if m.canApprove() {
		bar = append(bar, kittui.BarAction{Action: actApprove, Label: textKeyApprove})
	}
	if m.canReject() {
		bar = append(bar, kittui.BarAction{Action: actReject, Label: textKeyReject})
	}
	if len(m.grantHints()) > 0 {
		bar = append(bar, kittui.BarAction{Action: actEdit, Label: textKeyGrantExpiry})
	}
	return bar
}
