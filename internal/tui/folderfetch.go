package tui

import (
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// fetchDone reports the fetch of one folder: its own entry of the answer, else the answer itself.
func (m *Model) fetchDone(res control.RepoFetchResult, dir string, done func(string, ...string)) {
	t := m.text
	head, remote, newer := res.Head, res.RemoteHead, res.UpdatesAvailable
	if i := slices.IndexFunc(res.Sources, func(s control.RepoFetchSource) bool { return s.Dir == dir }); i >= 0 {
		e := res.Sources[i]
		if e.Error != "" {
			m.failAs("fetch:"+dir, t.Lookup(textFetchFailed, dir, e.Error))
			return
		}
		head, remote, newer = e.Head, e.RemoteHead, e.UpdatesAvailable
	}
	m.msgs.Settle("fetch:" + dir)
	text := t.Lookup(textDoneFetchedCurrent, dir)
	if newer {
		text = t.Lookup(textDoneFetchedNew, dir)
	}
	done(text, t.Lookup(textDetailHead, short(head)), t.Lookup(textDetailRemote, short(remote)))
}
