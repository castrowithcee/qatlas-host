package tuiparts

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// NewThemeSet is the set of themes both interfaces offer: the kit's built-in ones and its two dark themes.
func NewThemeSet() (*kittui.ThemeSet, error) {
	return kittui.NewThemeSet([]kittui.Theme{kittui.DarkTheme("dark"), kittui.PastelTheme("pastel")})
}
