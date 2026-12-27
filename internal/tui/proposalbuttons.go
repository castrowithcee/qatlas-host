package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// proposalButtons are the actions that decide the open proposal and can be done now, in the order of
// their weight: approve first, then reject, then the expiry of a grant. They come from the same checks as the key line.
func (m *Model) proposalButtons() []kittui.Hint {
	var out []kittui.Hint
	if m.canApprove() {
		out = append(out, kittui.Hint{Action: actApprove, Label: textKeyApprove})
	}
	if m.canReject() {
		out = append(out, kittui.Hint{Action: actReject, Label: textKeyReject})
	}
	if len(m.grantHints()) > 0 {
		out = append(out, kittui.Hint{Action: actEdit, Label: textKeyGrantExpiry})
	}
	return out
}
