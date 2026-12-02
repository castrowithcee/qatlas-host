package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

type secretsMsg struct {
	stack string
	gen   int
	res   control.SecretListResult
	err   error
}

// readSecrets reads the key names of the secrets of the stack shown.
func (m *Model) readSecrets() tea.Cmd {
	d := &m.detail
	if d.stack == "" || d.sec.loading {
		return nil
	}
	d.sec.loading = true
	ctx, b, stack, gen := m.engineCtx(d.engine), m.backend, d.stack, d.gen
	return func() tea.Msg {
		res, err := b.Secrets(ctx, stack)
		return secretsMsg{stack: stack, gen: gen, res: res, err: err}
	}
}

func (m *Model) applySecrets(msg secretsMsg) {
	d := &m.detail
	if msg.gen != d.gen || msg.stack != d.stack {
		return
	}
	d.sec.loading = false
	if d.sec.err = msg.err; msg.err != nil {
		d.sec.loaded, d.secrets = false, control.SecretListResult{}
		return
	}
	d.sec.loaded, d.secrets = true, msg.res
}
