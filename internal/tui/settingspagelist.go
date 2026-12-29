package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// settingsPage is one page of the Settings screen, shown under its entry of Deployment or Host.
type settingsPage string

const (
	pageCreds    settingsPage = "credentials"
	pageWindow   settingsPage = "window"
	pageNotify   settingsPage = "notifications"
	pageHooks    settingsPage = "webhooks"
	pageBackups  settingsPage = "backups"
	pageProfiles settingsPage = "profiles"
	pageLimits   settingsPage = "limits"
)

type settingsEntry struct {
	page  settingsPage
	title kittui.TextID
}

// settingsPages are the pages in the order of the sidebar under Deployment and Host, with the text of their title.
var settingsPages = []settingsEntry{
	{pageCreds, textPageCreds},
	{pageWindow, textPageWindow},
	{pageNotify, textPageNotify},
	{pageHooks, textPageHooks},
	{pageBackups, textPageBackups},
	{pageLimits, textPageLimits},
	{pageProfiles, textPageProfiles},
}
