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
	if _, err := checkText(layer, text); err != nil {
		return err
	}
	if known, err := Check([]byte(text), Options{KnownRecipes: true}); err != nil || !known.Fits() {
		return errors.New("the profile names a recipe that this host does not have")
	}
	return nil
}

// CheckOutgoing checks the text of a profile before this computer proposes it to another host and returns its format
// version: everything CheckForeign refuses there but an unknown recipe, which that host decides. Its refusals name the
// fields, as those of Check, and no value.
func CheckOutgoing(layer, text string) (format int, err error) {
	l, err := ParseLayer(layer)
	if err != nil {
		return 0, err
	}
	if err := checkVisible(text); err != nil {
		return 0, err
	}
	if err := CheckStored([]byte(text)); err != nil {
		return 0, err
	}
	return checkText(l, text)
}

func checkVisible(text string) error {
	hidden := func(r rune) bool { return !unicode.IsGraphic(r) && !strings.ContainsRune("\n\r\t", r) }
	if !utf8.ValidString(text) || strings.ContainsFunc(text, hidden) {
		return errors.New("the profile holds a control character or is no UTF-8 text")
	}
	return nil
}

// checkText is CheckForeign without the names of the recipes.
func checkText(layer Layer, text string) (format int, err error) {
	if err := checkVisible(text); err != nil {
		return 0, err
	}
	data := []byte(text)
	report, err := Check(data, Options{})
	switch {
	case err != nil && report.Format != 0:
		return 0, fmt.Errorf("this host reads the profile format versions 1 to %d; the profile has another one", FormatVersion)
	case err != nil:
		return 0, err
	}
	if !report.Fits() {
		return 0, invalidEntries(report)
	}
	if err := Validate(layer, data); err != nil {
		return 0, errors.New("the profile does not fit the format")
	}
	return report.Format, nil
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
