package tuiparts

import (
	"maps"
	"strings"
	"sync"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/tui/icons"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// actionMeanings say what an own action of either interface means where the icon table of the kit has that meaning
// and the ID does not say it; its icon is then the one of the table.
var actionMeanings = map[kittui.ActionID]kittui.Meaning{
	"stackstart": kittui.MeaningStart, "servicestart": kittui.MeaningStart, "bknow": kittui.MeaningStart,
	"stackstop": kittui.MeaningStop, "servicestop": kittui.MeaningStop,
	"unpause":      kittui.MeaningResume,
	"stackrestart": kittui.MeaningRestart, "servicerestart": kittui.MeaningRestart, "hostreboot": kittui.MeaningRestart,
	"ctlservice": kittui.MeaningRestart, "ctlcontainer": kittui.MeaningRestart, "guideagain": kittui.MeaningRestart,
	"updatesrefresh": kittui.MeaningRefresh,
	"stackupdate":    kittui.MeaningUpdate, "updatemajor": kittui.MeaningUpdate,
	"fetch":          kittui.MeaningFetch,
	"updatesinstall": kittui.MeaningInstall, "updatessecurity": kittui.MeaningInstall, "ctlupdates": kittui.MeaningInstall,
	"recipeinstall": kittui.MeaningInstall, "installanyway": kittui.MeaningInstall,
	"serviceenable": kittui.MeaningEnable, "bkon": kittui.MeaningEnable,
	"servicedisable": kittui.MeaningDisable, "bkoff": kittui.MeaningDisable,
	"checkall": kittui.MeaningCheck, "ctlcheck": kittui.MeaningCheck, "bkcheck": kittui.MeaningCheck,
	"movecheck": kittui.MeaningCheck, "filecheck": kittui.MeaningCheck, "vpndns": kittui.MeaningCheck,
	"checkprobe": kittui.MeaningTest,
	"admit":      kittui.MeaningApprove, "assessaccept": kittui.MeaningApprove, "admitall": kittui.MeaningApproveAll,
	"yes": kittui.MeaningApply, "known": kittui.MeaningDone, "commitmerge": kittui.MeaningCommit,
	"anoclear": kittui.MeaningClear, "storageclean": kittui.MeaningClear,
	"cancelrun": kittui.MeaningCancel, "no": kittui.MeaningCancel, "abortconflict": kittui.MeaningCancel,
	"ctlwithdraw": kittui.MeaningCancel, "ctlmovecancel": kittui.MeaningCancel,
	"unpin":       kittui.MeaningPin,
	"stackremove": kittui.MeaningDelete, "removesettings": kittui.MeaningDelete, "hookremove": kittui.MeaningDelete,
	"vpnmemberremove": kittui.MeaningDelete, "grantremove": kittui.MeaningDelete, "messages.removeall": kittui.MeaningDelete,
	"profilesourceremove": kittui.MeaningDisconnect, "netleave": kittui.MeaningDisconnect,
	"hookadd": kittui.MeaningNew, "pair": kittui.MeaningNew, "grantadd": kittui.MeaningNew, "remote": kittui.MeaningNew,
	"netjoin": kittui.MeaningNew, "vpnjoin": kittui.MeaningNew, "ctldevice": kittui.MeaningNew,
	"vpndevice": kittui.MeaningNew, "datadirs": kittui.MeaningNew,
	"containerlogs": kittui.MeaningLogs, "servicelog": kittui.MeaningLogs, "showlog": kittui.MeaningLogs,
	"changes": kittui.MeaningDiff, "showchanges": kittui.MeaningDiff, "showcommit": kittui.MeaningDiff,
	"profilecompare": kittui.MeaningDiff, "bkcompare": kittui.MeaningDiff, "programcheck": kittui.MeaningDiff,
	"bkbrowse":  kittui.MeaningFiles,
	"bkshowkey": kittui.MeaningDetails, "ctlshowkeys": kittui.MeaningDetails, "stackdetail": kittui.MeaningDetails,
	"bksnapshots": kittui.MeaningVersions,
	"tickready":   kittui.MeaningSelect, "adoptall": kittui.MeaningSelect, "choose": kittui.MeaningSelect,
	"notescollapse": kittui.MeaningCollapse, "notesexpand": kittui.MeaningExpand,
	"loglevel": kittui.MeaningFilter, "statsperiod": kittui.MeaningFilter,
	"savelog": kittui.MeaningSave, "backupform": kittui.MeaningBackup,
	"rollback":    kittui.MeaningUndo,
	"stackexport": kittui.MeaningExport, "profileexport": kittui.MeaningExport, "bkexport": kittui.MeaningExport,
	"stackimport": kittui.MeaningImport, "bkimport": kittui.MeaningImport, "vpnimport": kittui.MeaningImport,
	"vpnaccept": kittui.MeaningInsert, "ctlprofile": kittui.MeaningSend,
	"ctlmove": kittui.MeaningMove, "vpnmove": kittui.MeaningMove, "adoptrun": kittui.MeaningMove,
	"moveup": kittui.MeaningSortAscending, "movedown": kittui.MeaningSortDescending,
	"guidenext": kittui.MeaningNext, "logsnext": kittui.MeaningNext, "logsprev": kittui.MeaningBack,
}

// actionIcons name the icons of the own actions that only qhost has. An action without a fitting icon is not listed.
var actionIcons = map[kittui.ActionID]kittui.IconName{
	"held": icons.Hourglass, "work": icons.Hourglass,
	"deploy": icons.Send, "profiletake": icons.Download, "ctlrecipe": icons.Package, "diagnose": icons.Package,
	"recipecorrect": icons.Tool, "assessfix": icons.Tool,
	"checkform": icons.ClipboardList, "netadopt": icons.Check, "reject": icons.Forbidden,
	"unban": icons.CircleMinus, "showbans": icons.Forbidden,
	"composeform": icons.FileCode, "fsfile": icons.FileSettings, "fsprofile": icons.Box,
	"history": icons.Clock, "rollbackkeep": icons.Versions, "promote": icons.Versions,
	"rebootlist": icons.List, "help.outline": icons.List,
	"skip":  icons.SkipForward,
	"vault": icons.Vault, "rekey": icons.Key, "rekeystation": icons.Key, "stationrekey": icons.Key,
	"passphrase": icons.Key, "bkkeepkeys": icons.Key, "stationaccess": icons.Badge,
	"acl": icons.User, "secure": icons.ShieldLock, "sshvpn": icons.ShieldLock, "openport": icons.Shield,
	"withremote": icons.Link, "follow": icons.Link, "profilesource": icons.Link,
	"instance": icons.Server, "managehost": icons.Server, "rootless": icons.Container, "setupdeploy": icons.Wand,
	"ctlroute": icons.Sitemap, "ctlgroup": icons.Tags, "ctlmoves": icons.Truck,
	"rollbackdata": icons.Database,
}

// iconFor is the icon of an action that brings none: that of its meaning in the table of the kit, else its own.
func iconFor(id kittui.ActionID) kittui.IconName {
	meaning, ok := actionMeanings[id]
	if !ok {
		meaning, ok = kittui.MeaningOf(id)
	}
	if ok {
		return kittui.StandardIcons()[meaning]
	}
	return actionIcons[id]
}

// glyphs holds the icons of the kit by name; the set is built once, as it is read on every screen.
var glyphs = sync.OnceValue(func() map[kittui.IconName]kittui.Icon {
	byName := map[kittui.IconName]kittui.Icon{}
	for _, icon := range icons.General() {
		byName[icon.Name] = icon
	}
	return byName
})

// Glyph is the icon name as text for the parts of the frame that take no IconName, in the form the preference value
// chooses; unknown values fall back to unicode.
func Glyph(name kittui.IconName, value string) string {
	switch value {
	case uiprefs.IconsNone:
		return ""
	case uiprefs.IconsNerdFont:
		return glyphs()[name].NerdFont
	}
	return glyphs()[name].Symbol
}

// NewIcons is the icon set of the kit without its pictures, which the interfaces do not offer.
func NewIcons() *kittui.Icons {
	list := icons.General()
	for i := range list {
		list[i].Picture = kittui.Picture{}
	}
	set, err := kittui.NewIcons(kittui.IconsSpec{Icons: list, Environ: []string{}})
	if err != nil {
		panic(err) // the set of the kit is checked by a test of the kit
	}
	return set
}

// iconSets holds one set for each value of the preference. A set is chosen when it is made and never changes
// after that, so every model draws with the same ones.
var iconSets = map[string]func() *kittui.Icons{
	uiprefs.IconsUnicode:  iconSet(uiprefs.IconsUnicode),
	uiprefs.IconsNerdFont: iconSet(uiprefs.IconsNerdFont),
	uiprefs.IconsNone:     iconSet(uiprefs.IconsNone),
}

func iconSet(value string) func() *kittui.Icons {
	return sync.OnceValue(func() *kittui.Icons {
		set := NewIcons()
		choice := uiprefs.Prefs{Icons: value}.IconChoice()
		choice.NoPictures = true
		if err := set.Choose(choice); err != nil {
			panic(err) // the choice of a preference is always known
		}
		return set
	})
}

func iconsOf(prefs uiprefs.Prefs) *kittui.Icons {
	if set, ok := iconSets[prefs.Icons]; ok {
		return set()
	}
	return iconSets[uiprefs.IconsUnicode]()
}

// WithIcons are the styles with the icons in the form the preference chooses.
func WithIcons(styles kittui.Styles, prefs uiprefs.Prefs) kittui.Styles {
	return styles.WithIcons(iconsOf(prefs))
}

// PlaceIcons turns the icons of a drawn screen into their glyphs; it comes after everything drawn over the screen.
// Each line is placed on its own, which spares reading the lines without an icon: the screen is painted line by line,
// and without pictures no icon needs to know its row.
func PlaceIcons(prefs uiprefs.Prefs, styles kittui.Styles, view string, width int) string {
	set := iconsOf(prefs)
	lines := strings.Split(view, "\n")
	for i := range lines {
		lines[i], _ = set.Place(styles, lines[i], width, 1)
	}
	return strings.Join(lines, "\n")
}

// ActionIcons are the icons NewKeymap gives the own actions.
func ActionIcons() map[kittui.ActionID]kittui.IconName {
	out := maps.Clone(actionIcons)
	for id := range actionMeanings {
		out[id] = iconFor(id)
	}
	return out
}

// ActionMeanings are the meanings of the own actions, for the check of the icon table.
func ActionMeanings() map[kittui.ActionID]kittui.Meaning { return maps.Clone(actionMeanings) }
