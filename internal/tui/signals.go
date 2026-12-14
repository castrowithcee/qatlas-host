package tui

import (
	"context"
	"os"
	"syscall"

	tea "charm.land/bubbletea/v2"
)

// newProgram is the program of the interface with its own handling of the signals sigs delivers: SIGTERM and SIGHUP quit,
// SIGINT is dropped. On the raw terminal Ctrl-C is a key, so a SIGINT comes from a Ctrl-C while a command such as sudo
// holds the terminal, and the program may read it only after the command gave the terminal back: Bubble Tea's own
// handler then ends the interface. The signal stays caught, not ignored, so the command still gets it.
func newProgram(ctx context.Context, m tea.Model, sigs <-chan os.Signal, opts ...tea.ProgramOption) *tea.Program {
	p := tea.NewProgram(m, append(opts, tea.WithContext(ctx), tea.WithoutSignalHandler())...)
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case s := <-sigs:
				if s == syscall.SIGTERM || s == syscall.SIGHUP {
					// Not p.Quit: it drops the request while Run has not started yet.
					p.Send(tea.Quit())
				}
			}
		}
	}()
	return p
}
