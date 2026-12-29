package tuiparts

import (
	"slices"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// SettingsKeys are the keys of the settings: those of a form, the search and the answers about unsaved changes.
func SettingsKeys() kittui.SettingsKeys {
	return kittui.SettingsKeys{Form: FormKeys(), Search: kittui.ActionSearch, Discard: ActYes, Keep: ActNo}
}

// DeviceSections are the sections of the settings with the preferences p of the device, which take effect at once
// through apply. The switch of tips stands behind that of the right click; keep says which fields of the kit the
// interface has.
func DeviceSections(s uiprefs.Settings, p uiprefs.Prefs, tips Tooltips, keep func(kittui.FieldID) bool,
	apply func(kittui.FieldID, kittui.FormValue) []kittui.FormProblem) ([]kittui.SettingsSection, error) {
	sections, err := s.Sections(p, apply)
	if err != nil {
		return nil, err
	}
	for i := range sections {
		fields := slices.DeleteFunc(sections[i].Fields, func(f kittui.FormField) bool { return !keep(f.ID) })
		if at := slices.IndexFunc(fields, func(f kittui.FormField) bool { return f.ID == uiprefs.FieldRightClick }); at >= 0 {
			fields = slices.Insert(fields, at+1, tips.Field())
		}
		sections[i].Fields = fields
	}
	return slices.DeleteFunc(sections, func(s kittui.SettingsSection) bool { return len(s.Fields) == 0 }), nil
}
