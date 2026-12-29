package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// settingsPage is one page of the Settings screen, shown under its sub-tab of Deployment, Host or Settings.
type settingsPage string

const (
	pageGeneral    settingsPage = "general"
	pageHost       settingsPage = "host"
	pageCreds      settingsPage = "credentials"
	pageSchedule   settingsPage = "schedule"
	pageWindow     settingsPage = "window"
	pageNotify     settingsPage = "notifications"
	pageHooks      settingsPage = "webhooks"
	pageBackups    settingsPage = "backups"
	pageHostNotify settingsPage = "hostnotifications"
	pageStorage    settingsPage = "storage"
	pageAreas      settingsPage = "areas"
	pageProfiles   settingsPage = "profiles"
	pageLimits     settingsPage = "limits"
)

type settingsEntry struct {
	page  settingsPage
	title kittui.TextID
}

// settingsPages are the pages in the order of their sub-tabs under Deployment, Host and Settings, with the text of
// their title.
var settingsPages = []settingsEntry{
	{pageGeneral, textPageGeneral},
	{pageHost, textPageHostSettings},
	{pageCreds, textPageCreds},
	{pageSchedule, textPageSchedule},
	{pageWindow, textPageWindow},
	{pageNotify, textPageNotify},
	{pageHooks, textPageHooks},
	{pageBackups, textPageBackups},
	{pageLimits, textPageLimits},
	{pageHostNotify, textPageHostNotify},
	{pageStorage, textPageStorage},
	{pageAreas, textPageAreas},
	{pageProfiles, textPageProfiles},
}
