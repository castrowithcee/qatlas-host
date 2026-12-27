package tuiparts

import (
	"fmt"
	"maps"
	"os"

	"go.yaml.in/yaml/v3"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// The keys of tui.yaml that uiprefs does not know. Loading ignores them, and a save of an older binary drops them,
// which leaves the defaults.
const (
	TooltipsKey   = "tooltips"
	SudoForgetKey = "sudo_forget_minutes"
)

// FieldTooltips is the General field of the tooltips.
const FieldTooltips kittui.FieldID = "tooltips"

// Tooltips is the preference of the tooltips; the zero value shows them.
type Tooltips struct {
	Off bool
	// Set tells the device store the value that the next save of the preferences writes; nil when there is nothing
	// to tell.
	Set func(off bool)
}

// Change hands a new value to the store.
func (t *Tooltips) Change(off bool) {
	t.Off = off
	if t.Set != nil {
		t.Set(off)
	}
}

// Field is the General switch of the tooltips.
func (t Tooltips) Field() kittui.FormField {
	value := uiprefs.ChoiceOn
	if t.Off {
		value = uiprefs.ChoiceOff
	}
	return kittui.FormField{ID: FieldTooltips, Kind: kittui.FieldChoice, Label: TextFieldTooltips, Hint: TextHintTooltips,
		Choices: []kittui.Choice{{ID: kittui.ChoiceID(uiprefs.ChoiceOn), Label: kittui.TextValueOn},
			{ID: kittui.ChoiceID(uiprefs.ChoiceOff), Label: kittui.TextValueOff}},
		Value: kittui.FormValue{Choice: kittui.ChoiceID(value)}}
}

// Take is the value of the confirmed change of the field id, the current one for another field.
func (t Tooltips) Take(id kittui.FieldID, v kittui.FormValue) (off bool) {
	if id != FieldTooltips {
		return t.Off
	}
	return v.Choice == kittui.ChoiceID(uiprefs.ChoiceOff)
}

// LoadTooltips reads whether the file at path switches the tooltips off. A missing file or key leaves them on.
func LoadTooltips(path string) (off bool, warnings []string) {
	v, ok := readKeys(path)[TooltipsKey]
	if !ok {
		return false, nil
	}
	if on, isBool := v.(bool); isBool {
		return !on, nil
	}
	return false, []string{fmt.Sprintf("%s: %s %v is not true or false, using true", path, TooltipsKey, v)}
}

// SavePrefs writes p to path with the keys of set, and keeps those of the keys above that the file holds and set
// does not name, so that neither interface drops the settings of the other.
func SavePrefs(path string, p uiprefs.Prefs, schema uiprefs.Schema, set map[string]any) error {
	held := readKeys(path)
	keys := map[string]any{}
	for _, key := range []string{TooltipsKey, SudoForgetKey} {
		if v, ok := held[key]; ok {
			keys[key] = v
		}
	}
	maps.Copy(keys, set)
	schema.WriteKeys = keys
	return uiprefs.Save(path, p, schema)
}

// readKeys are the keys of the file at path, none where it cannot be read, about which uiprefs.Load warns.
func readKeys(path string) map[string]any {
	var raw map[string]any
	data, err := os.ReadFile(path)
	if err != nil || yaml.Unmarshal(data, &raw) != nil {
		return nil
	}
	return raw
}
