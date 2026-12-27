package recipes

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// ElsewhereFields are the settings of the recipe name that may be given for another host: all that are no secret.
// With configure those an installation keeps when they are not named are left out: this host does not know their value
// there, and its own default would change them. It is empty for a recipe this program does not know, and with configure
// for a release, which has nothing to set up after its install.
func ElsewhereFields(name string, configure bool) []recipe.Setting {
	rec, _ := Default().Get(name)
	if _, release := rec.Release(); release && configure {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(rec.Settings), func(s recipe.Setting) bool { return s.Secret() || configure && s.Older != "" })
}

// KeptElsewhere are the keys of the settings that ElsewhereFields leaves out with configure although they are no secret.
func KeptElsewhere(name string) (keys []string) {
	rec, _ := Default().Get(name)
	for _, s := range rec.Settings {
		if s.Older != "" {
			keys = append(keys, s.Key)
		}
	}
	return keys
}

// Elsewhere reports whether the recipe name can be installed on another host and whether one that is installed there can
// be set up, with values CheckElsewhereSettings accepts. Both are false for a recipe this program does not know.
func Elsewhere(name string) (install, configure bool) {
	rec, ok := Default().Get(name)
	return ok && len(rec.MadeSecrets()) == 0 && rec.RequireSecrets(nil) == nil, len(ElsewhereFields(name, true)) > 0
}

// CheckElsewhereSettings refuses to send the install of the recipe name, or with configure its settings, to another host
// when this program knows that what is given cannot work there. Settings have the form key=value and hold no secret and
// no option. It leaves out every rule that depends on the system of this host. The other host decides itself, so a recipe
// this program does not know passes without settings; with settings it is refused, since a secret among them would not be
// recognized. No error holds a value.
func CheckElsewhereSettings(name string, settings []string, configure bool) error {
	rec, ok := Default().Get(name)
	switch {
	case ok:
		return checkElsewhere(rec, settings, configure)
	case len(settings) > 0:
		return fmt.Errorf("this version does not know the recipe %s, so it cannot tell whether a setting is a secret", name)
	}
	return nil
}

func checkElsewhere(rec recipe.Recipe, settings []string, configure bool) error {
	name := rec.Name
	if !configure && len(rec.MadeSecrets()) > 0 {
		return fmt.Errorf("%s cannot be proposed: its install makes a key in the vault of that host, which an administrator does there", name)
	}
	given, err := givenSettings(rec, settings)
	if err != nil {
		return err
	}
	if configure && len(given) == 0 && slices.ContainsFunc(rec.Settings, func(s recipe.Setting) bool { return !s.Secret() }) {
		return fmt.Errorf("no setting of %s is named, so all would go back to their defaults", name)
	}
	if _, err := rec.Check(given); err != nil {
		return fmt.Errorf("%s cannot be proposed with these settings: %w", name, err)
	}
	if configure {
		// The secrets of a recipe that is installed are kept on that host.
		return nil
	}
	if err := rec.RequireSecrets(nil); err != nil {
		return fmt.Errorf("%s cannot be proposed without its secret, which an administrator enters on that host: %w", name, err)
	}
	return nil
}

func givenSettings(rec recipe.Recipe, settings []string) (map[string]string, error) {
	given := map[string]string{}
	for _, kv := range settings {
		key, value, ok := strings.Cut(kv, "=")
		switch {
		case strings.HasPrefix(kv, "-"):
			return nil, errors.New("an option of a recipe is chosen by an administrator on that host")
		case !ok:
			return nil, errors.New("a setting is given as key=value")
		case slices.ContainsFunc(rec.Settings, func(s recipe.Setting) bool { return s.Key == key && s.Secret() }):
			return nil, fmt.Errorf("the setting %s is secret and is entered on that host only", key)
		}
		if _, dup := given[key]; dup {
			return nil, fmt.Errorf("the setting %s is given twice", key)
		}
		given[key] = value
	}
	return given, nil
}
