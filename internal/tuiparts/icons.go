package tuiparts

import (
	"maps"
	"strings"
	"sync"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/tui/icons"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// actionIcons name the icons of the own actions of both interfaces, so that an action looks the same on every page.
// The standard actions of the kit bring theirs; an action without a fitting icon is not listed.
var actionIcons = map[kittui.ActionID]kittui.IconName{
	// Running and stopping.
	"stackstart": icons.Play, "servicestart": icons.Play, "resume": icons.Play, "unpause": icons.Play,
	"admit": icons.Play, "admitall": icons.Play, "bknow": icons.Play,
	"stackstop": icons.Stop, "servicestop": icons.Stop,
	"pause": icons.Pause, "held": icons.Pause,
	"stackrestart": icons.Exchange, "servicerestart": icons.Exchange, "hostreboot": icons.Exchange,
	"ctlservice": icons.Exchange, "ctlcontainer": icons.Exchange, "updatesrefresh": icons.Exchange,
	"guideagain":    icons.Exchange,
	"serviceenable": icons.CirclePlus, "bkon": icons.CirclePlus,
	"servicedisable": icons.CircleMinus, "bkoff": icons.CircleMinus,
	// Updates and software.
	"stackupdate": icons.Download, "updatemajor": icons.Download, "fetch": icons.Download,
	"updatesinstall": icons.Download, "updatessecurity": icons.Download, "ctlupdates": icons.Download,
	"profiletake": icons.Download, "deploy": icons.Send, "ctlprofile": icons.Send, "checkprobe": icons.Send,
	"recipeinstall": icons.Package, "ctlrecipe": icons.Package,
	"recipecorrect": icons.Tool, "assessfix": icons.Tool,
	// Checking and deciding.
	"check": icons.Search, "checkall": icons.Search, "ctlcheck": icons.Search,
	"test": icons.Target, "bkcheck": icons.Target,
	"checkform": icons.ClipboardCheck, "movecheck": icons.ClipboardCheck, "tickready": icons.ClipboardCheck,
	"adoptall":     icons.ClipboardCheck,
	"programcheck": icons.ShieldCheck, "filecheck": icons.FileCheck, "vpndns": icons.Globe,
	"approve": icons.Check, "assessaccept": icons.Check, "commit": icons.Check, "commitmerge": icons.Check,
	"known": icons.Check, "anoclear": icons.Check, "netadopt": icons.Check, "yes": icons.Check,
	"reject":    icons.Forbidden,
	"cancelrun": icons.CircleCross, "no": icons.CircleCross, "abortconflict": icons.CircleCross,
	"ctlwithdraw": icons.CircleCross, "ctlmovecancel": icons.CircleCross,
	"pin": icons.Pin, "unpin": icons.Pin,
	// Removing and adding.
	"stackremove": icons.Trash, "removesettings": icons.Trash, "hookremove": icons.Trash,
	"vpnmemberremove": icons.Trash, "messages.removeall": icons.Trash,
	"profilesourceremove": icons.CircleMinus, "grantremove": icons.CircleMinus, "netleave": icons.CircleMinus,
	"unban": icons.CircleMinus, "showbans": icons.Forbidden,
	"hookadd": icons.Plus, "pair": icons.Plus, "ctldevice": icons.Mobile, "vpndevice": icons.Mobile,
	// Reading.
	"containerlogs": icons.FileText, "servicelog": icons.FileText, "showlog": icons.FileText,
	"changes": icons.FileDiff, "showchanges": icons.FileDiff, "showcommit": icons.FileDiff,
	"profilecompare": icons.FileDiff, "bkcompare": icons.FileDiff,
	"composeform": icons.FileCode, "fsfile": icons.FileSettings, "fsprofile": icons.FileSettings,
	"files": icons.FolderOpen, "bkbrowse": icons.FolderOpen, "datadirs": icons.Folder,
	"history": icons.Clock, "bksnapshots": icons.Versions, "rollbackkeep": icons.Versions, "promote": icons.Versions,
	"bkshowkey": icons.Eye, "ctlshowkeys": icons.Eye, "stackdetail": icons.Eye,
	"rebootlist": icons.List, "help.outline": icons.List,
	"loglevel": icons.Filter, "statsperiod": icons.Filter,
	// Saving and moving data.
	"savelog": icons.Floppy, "diagnose": icons.Package, "backupform": icons.Archive,
	"stackexport": icons.FileUpload, "profileexport": icons.FileUpload, "bkexport": icons.FileUpload,
	"stackimport": icons.FileDownload, "bkimport": icons.FileDownload, "vpnimport": icons.FileDownload,
	"vpnaccept": icons.Clipboard,
	"ctlmove":   icons.Truck, "ctlmoves": icons.Truck, "vpnmove": icons.Truck, "adoptrun": icons.Truck,
	"moveup": icons.SortAscending, "movedown": icons.SortDescending,
	"guidenext": icons.SkipForward, "skip": icons.SkipForward, "logsnext": icons.SkipForward,
	// Access and connections.
	"vault": icons.Vault, "rekey": icons.Key, "rekeystation": icons.Key, "stationrekey": icons.Key,
	"passphrase": icons.Key, "bkkeepkeys": icons.Key, "grantadd": icons.Badge, "stationaccess": icons.Badge,
	"acl": icons.User, "secure": icons.ShieldLock, "sshvpn": icons.ShieldLock, "openport": icons.Shield,
	"remote": icons.Link, "withremote": icons.Link, "follow": icons.Link, "profilesource": icons.Link,
	"netjoin": icons.CloudConnection, "vpnjoin": icons.CloudConnection,
	// Others.
	"instance": icons.Server, "managehost": icons.Server, "rootless": icons.Container, "setupdeploy": icons.Wand,
	"storageclean": icons.Wand, "work": icons.Hourglass, "ctlroute": icons.Sitemap, "ctlgroup": icons.Tags,
	"rollbackdata": icons.Database,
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
func ActionIcons() map[kittui.ActionID]kittui.IconName { return maps.Clone(actionIcons) }
