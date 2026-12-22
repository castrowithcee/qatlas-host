package tuiparts

import (
	"strings"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// SettingField is the field of a setting of a recipe, filled with value. A masked one starts empty.
func SettingField(kind kittui.FieldKind, key, label, help, value string, choices []string) kittui.FormField {
	f := kittui.FormField{ID: kittui.FieldID(key), Kind: kittui.FieldText, Label: DataLabel(label), Hint: DataLabel(help)}
	switch kind {
	case kittui.FieldMasked, kittui.FieldMaskedBlock:
		f.Kind = kind
	case kittui.FieldChoice:
		f.Kind = kind
		for _, c := range choices {
			f.Choices = append(f.Choices, kittui.Choice{ID: kittui.ChoiceID(c), Text: c})
		}
		if value == "" {
			value = choices[0]
		}
		f.Value.Choice = kittui.ChoiceID(value)
	default:
		f.Value.Text = value
	}
	return f
}

// SettingValue is what the person gave in the field of a setting of kind that is not masked.
func SettingValue(kind kittui.FieldKind, v kittui.FormValue) string {
	if kind == kittui.FieldChoice {
		return string(v.Choice)
	}
	return strings.TrimSpace(v.Text)
}
