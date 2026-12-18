package cli

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/displayname"
	"github.com/castrowithcee/qatlas-host/internal/tui"
)

var _ tui.DisplayNameBackend = (*engineBackend)(nil)

// DisplayName reads the display name from its file, as 'qhost host display-name show' does. A file that cannot be
// used is the problem of the answer, not an error.
func (b *engineBackend) DisplayName(_ context.Context) (tui.DisplayNameInfo, error) {
	name, err := displayname.Read(displayNameFile())
	if err != nil {
		return tui.DisplayNameInfo{Problem: err.Error()}, nil
	}
	return tui.DisplayNameInfo{Name: name}, nil
}
