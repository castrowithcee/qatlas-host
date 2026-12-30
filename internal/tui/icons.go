package tui

import (
	kittui "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/tui/icons"
	"github.com/castrowithcee/qatlas-kit/uiprefs"

	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// iconSet holds the glyphs of one value of the icons preference. The frame itself leaves them out in an ASCII
// terminal and when a glyph fails the kit's width check.
type iconSet struct {
	logo  string
	areas map[kittui.AreaID]string
}

// areaIcons name the icons of the areas after the icon table of the kit where it knows the place.
var areaIcons = map[kittui.AreaID]kittui.IconName{
	areaOverview: icons.LayoutGrid, areaHost: icons.Desktop, areaSecurity: icons.Shield, areaBackups: icons.Archive,
	areaMonitoring: icons.ChartArea, areaSoftware: icons.Package, areaNetwork: icons.Globe,
	areaDeployment: icons.Send, areaControl: icons.Server, areaPlatform: icons.Settings,
}

var (
	unicodeIcons  = areaGlyphs("◆", uiprefs.IconsUnicode)
	nerdFontIcons = areaGlyphs("\uf135", uiprefs.IconsNerdFont)
)

func areaGlyphs(logo, value string) iconSet {
	set := iconSet{logo: logo, areas: map[kittui.AreaID]string{}}
	for id, name := range areaIcons {
		set.areas[id] = tuiparts.Glyph(name, value)
	}
	return set
}

// iconsFor returns the glyphs of the preference value; unknown values fall back to unicode, only none gives
// no icons.
func iconsFor(value string) iconSet {
	switch value {
	case uiprefs.IconsNerdFont:
		return nerdFontIcons
	case uiprefs.IconsNone:
		return iconSet{}
	}
	return unicodeIcons
}

// areasWith is areas() with the icons of the set.
func areasWith(set iconSet) []kittui.Area {
	as := areas()
	for i := range as {
		as[i].Icon = set.areas[as[i].ID]
	}
	return as
}
