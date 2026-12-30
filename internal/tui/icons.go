package tui

import (
	kittui "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/tui/icons"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// areaIcons name the icons of the areas after the icon table of the kit where it knows the place.
var areaIcons = map[kittui.AreaID]kittui.IconName{
	areaOverview: icons.LayoutGrid, areaHost: icons.Desktop, areaSecurity: icons.Shield, areaBackups: icons.Archive,
	areaMonitoring: icons.ChartArea, areaSoftware: icons.Package, areaNetwork: icons.Globe,
	areaDeployment: icons.Send, areaControl: icons.Server, areaPlatform: icons.Settings,
}

// logoFor is the glyph before the product name; unknown values fall back to unicode. The frame itself leaves it out
// in an ASCII terminal.
func logoFor(value string) string {
	switch value {
	case uiprefs.IconsNerdFont:
		return "\uf135"
	case uiprefs.IconsNone:
		return ""
	}
	return "◆"
}
