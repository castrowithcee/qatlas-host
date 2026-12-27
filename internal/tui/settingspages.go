package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// pageLines are the lines of the pages that are text.
func (m *Model) pageLines(width, height int) []string {
	switch m.set.page {
	case pageSchedule:
		return m.scheduleLinesPage(width)
	case pageWindow:
		return m.windowLines(width, height)
	case pageHooks:
		return m.hookLines(width)
	case pageBackups:
		return m.hostBackupLines(width)
	case pageAreas:
		return m.areaLines(width)
	case pageProfiles:
		return m.profileLines(width)
	case pageLimits:
		return m.limitLines(width)
	}
	return nil
}

// pageReader is the read of a page whose reader prepares it.
func (m *Model) pageReader(p settingsPage) func() (any, error) {
	switch p {
	case pageStorage:
		return m.storageReader()
	case pageProfiles:
		return m.profileReader()
	}
	return m.limitsReader()
}

// pagePart is the read state of a page, nil for a page that reads nothing of its own.
func (s *settingsState) pagePart(p settingsPage) *part {
	switch p {
	case pageCreds:
		return &s.creds
	case pageSchedule:
		return &s.schedPart
	case pageWindow:
		return &s.window
	case pageNotify, pageHostNotify:
		return &s.notify
	case pageHooks:
		return &s.hooks
	case pageBackups:
		return &s.backups
	case pageStorage:
		return &s.storage
	case pageProfiles:
		return &s.profiles
	case pageLimits:
		return &s.limits
	}
	return nil
}

// partLines say why a page shows nothing yet.
func (m *Model) partLines(p part, width int) []string {
	switch {
	case p.err != nil:
		return nil
	case p.loading:
		return []string{m.line(detailIndent, kittui.StyleHint, m.text.Lookup(textDetailLoading), width)}
	}
	return nil
}
