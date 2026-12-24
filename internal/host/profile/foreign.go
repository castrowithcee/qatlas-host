package profile

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// CheckForeign checks the text of a profile that another host proposes for the layer: that it fits as a stored profile,
// that this host has every recipe it names and that it holds nothing a terminal would act on. No refusal repeats anything
// of the text.
func CheckForeign(layer Layer, text string) error {
	hidden := func(r rune) bool { return !unicode.IsGraphic(r) && !strings.ContainsRune("\n\r\t", r) }
	if !utf8.ValidString(text) || strings.ContainsFunc(text, hidden) {
		return errors.New("the profile holds a control character or is no UTF-8 text")
	}
	data := []byte(text)
	report, err := Check(data, Options{})
	switch {
	case err != nil && report.Format != 0:
		return fmt.Errorf("this host reads the profile format versions 1 to %d; the profile has another one", FormatVersion)
	case err != nil:
		return err
	}
	if !report.Fits() {
		return invalidEntries(report)
	}
	if err := Validate(layer, data); err != nil {
		return errors.New("the profile does not fit the format")
	}
	if known, err := Check(data, Options{KnownRecipes: true}); err != nil || !known.Fits() {
		return errors.New("the profile names a recipe that this host does not have")
	}
	return nil
}

// invalidEntries names the building blocks that do not fit. Their messages and the names of unknown entries can carry
// text of the profile, so neither is passed on.
func invalidEntries(report Report) error {
	var bad []string
	for _, e := range report.Entries {
		if e.Status != StatusInvalid {
			continue
		}
		if strings.Contains(e.Message, "a password is only allowed") {
			return errors.New("the profile holds a password, which a proposal never carries")
		}
		if slices.Contains(BlockNames(), e.Name) {
			bad = append(bad, e.Name)
		} else {
			bad = append(bad, "an unknown entry")
		}
	}
	return fmt.Errorf("the profile does not fit the format in: %s", strings.Join(slices.Compact(bad), ", "))
}
