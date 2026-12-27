package tuiparts

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// WholeDialog is a dialog in the whole workspace, so that long lines stay whole and a terminal selects them without a
// frame: it never fits over the screen, so a window stack puts it into the workspace.
type WholeDialog struct{ *kittui.Dialog }

// Overlay says that the dialog does not fit.
func (WholeDialog) Overlay(kittui.Styles, string, int, int, kittui.Rect) (string, []kittui.Target, bool) {
	return "", nil, false
}
