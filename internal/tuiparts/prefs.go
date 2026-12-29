package tuiparts

import "github.com/castrowithcee/qatlas-kit/uiprefs"

// DefaultPrefs are the preferences without a file: the states stand in the status bar at the bottom.
func DefaultPrefs(schema uiprefs.Schema) uiprefs.Prefs {
	p := uiprefs.Default(schema)
	p.StatusBar = true
	return p
}

// LoadPrefs is uiprefs.Load with that default for a missing file or key too, both of which the kit reads as the top.
func LoadPrefs(path string, schema uiprefs.Schema) (uiprefs.Prefs, []string) {
	p, warnings := uiprefs.Load(path, schema)
	if _, stored := readKeys(path)["status_bar"]; !stored {
		p.StatusBar = true
	}
	return p, warnings
}
