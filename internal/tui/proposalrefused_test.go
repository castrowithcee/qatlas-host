package tui

import (
	"context"
	"slices"
	"strings"
	"testing"
)

// The message that an approval applied nothing outlives a refresh of the data; after the next key the
// following refresh takes it away.
func TestProposalRefusedMessageOutlivesARefreshUntilTheNextKey(t *testing.T) {
	const refused = "changed since it was shown, so nothing was applied"
	for name, c := range map[string]struct {
		backend func() *fakeBackend
		row     int
		open    []string
		change  func(b *fakeBackend)
	}{
		"folder": {approveBackend, 0, keys("y"), func(b *fakeBackend) {
			r := b.inspects[filesDir]
			r.PlannedFiles = append(slices.Clone(r.PlannedFiles), "demo/new-file.yaml")
			b.inspects[filesDir] = r
		}},
		"settings": {kindsBackend, kindSettingsRow, keys("y"), func(b *fakeBackend) { b.proposals[1].Fingerprint = "fp-other" }},
	} {
		t.Run(name, func(t *testing.T) {
			b := c.backend()
			m := proposalOpen(t, b, true, c.row)
			send(m, c.open...)
			c.change(b)
			send(m, "y")
			contains(t, m, refused)

			refresh(t, m, b)
			contains(t, m, refused)

			send(m, "down")
			refresh(t, m, b)
			if strings.Contains(m.render(), refused) {
				t.Fatalf("the message outlived the next key:\n%s", m.render())
			}
		})
	}
}

// refresh delivers a successful refresh of the data, as the interval or an action does.
func refresh(t *testing.T, m *Model, b *fakeBackend) {
	t.Helper()
	msg := fetch(context.Background(), b)
	if msg.err != nil || msg.problem != nil {
		t.Fatalf("the refresh failed: %v %v", msg.err, msg.problem)
	}
	_, cmd := m.Update(msg)
	drain(m, cmd)
}
