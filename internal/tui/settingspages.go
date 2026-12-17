package tui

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
	}
	return nil
}
