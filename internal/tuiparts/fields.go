package tuiparts

import (
	"strings"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// The constructors of the fields the forms are built from.

// Choice is one value of a choice field.
func Choice(id string, label kittui.TextID) kittui.Choice {
	return kittui.Choice{ID: kittui.ChoiceID(id), Label: label}
}

// ChoiceField is a field that takes one of choices.
func ChoiceField(id string, label, hint kittui.TextID, choices []kittui.Choice, value string) kittui.FormField {
	return kittui.FormField{ID: kittui.FieldID(id), Kind: kittui.FieldChoice, Label: label, Hint: hint, Choices: choices,
		Value: kittui.FormValue{Choice: kittui.ChoiceID(value)}}
}

// TextField is a field for a line of text.
func TextField(id string, label, hint kittui.TextID, value string) kittui.FormField {
	return kittui.FormField{ID: kittui.FieldID(id), Kind: kittui.FieldText, Label: label, Hint: hint, Value: kittui.FormValue{Text: value}}
}

// MaskedField is a field for a secret, which it never shows.
func MaskedField(id string, label, hint kittui.TextID) kittui.FormField {
	return kittui.FormField{ID: kittui.FieldID(id), Kind: kittui.FieldMasked, Label: label, Hint: hint}
}

// DataLabel turns a name into a choice label: the catalog has no text for it, so it stands as it is, with no brace a
// key placeholder could take.
func DataLabel(s string) kittui.TextID {
	return kittui.TextID(strings.NewReplacer("{", "(", "}", ")").Replace(s))
}
