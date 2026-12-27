package recipe

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-kit/tui"
)

// MaxValueBytes bounds one setting value.
const MaxValueBytes = 4096

// Setting is one field of the form of a recipe. Kind is a field kind of the kit; only the kinds below take a
// value a recipe can use. A masked kind is a secret: its value lives in the vault, never in the state file,
// in an argument, in the journal or in a template.
type Setting struct {
	Key     string
	Kind    tui.FieldKind
	Label   Text
	Help    Text
	Default string
	// Older is what an installation has that stored no value, because it is older than the setting. An empty one
	// means Default. A configure that does not name a setting with an Older keeps what the installation has, so
	// that nobody changes it unseen.
	Older string
	// Choices are the allowed values of a FieldChoice.
	Choices  []string
	Required bool
	// Valid, when set, is a further check of a non-empty value. Its error text must not hold the value.
	Valid func(string) error
}

// Secret reports whether the value is kept in the vault.
func (s Setting) Secret() bool { return s.Kind == tui.FieldMasked || s.Kind == tui.FieldMaskedBlock }

func (s Setting) validate() error {
	switch {
	case !NamePattern.MatchString(s.Key):
		return fmt.Errorf("the key is not valid")
	case s.Label.EN == "" || s.Label.DE == "" || s.Help.EN == "" || s.Help.DE == "":
		return fmt.Errorf("it needs a label and a help text in English and German")
	}
	switch s.Kind {
	case tui.FieldText, tui.FieldPath, tui.FieldMasked, tui.FieldMaskedBlock:
		if len(s.Choices) > 0 {
			return fmt.Errorf("only a choice has choices")
		}
	case tui.FieldChoice:
		if len(s.Choices) == 0 {
			return fmt.Errorf("a choice needs choices")
		}
	default:
		return fmt.Errorf("the field kind %q is not offered to recipes", s.Kind)
	}
	if s.Secret() && s.Default+s.Older != "" {
		return fmt.Errorf("a secret has no default")
	}
	for _, v := range []string{s.Default, s.Older} {
		if v == "" {
			continue
		}
		if err := s.check(v); err != nil {
			return fmt.Errorf("the default: %w", err)
		}
	}
	return nil
}

// Stored returns the settings stored for an installation of the recipe with the Older of each setting it has no value
// for.
func (r Recipe) Stored(settings map[string]string) map[string]string {
	out := map[string]string{}
	maps.Copy(out, settings)
	for _, s := range r.Settings {
		if out[s.Key] == "" && s.Older != "" {
			out[s.Key] = s.Older
		}
	}
	return out
}

// check validates one value of the setting. The error text never holds the value.
func (s Setting) check(v string) error {
	if err := s.checkKind(v); err != nil || s.Valid == nil {
		return err
	}
	return s.Valid(v)
}

func (s Setting) checkKind(v string) error {
	if len(v) > MaxValueBytes || !utf8.ValidString(v) {
		return fmt.Errorf("the value is not UTF-8 text of at most %d bytes", MaxValueBytes)
	}
	switch s.Kind {
	case tui.FieldChoice:
		if !slices.Contains(s.Choices, v) {
			return fmt.Errorf("the value is none of: %s", strings.Join(s.Choices, ", "))
		}
	case tui.FieldMaskedBlock:
		if strings.IndexFunc(v, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' }) >= 0 {
			return fmt.Errorf("the value has a control character")
		}
	case tui.FieldPath:
		if !filepath.IsAbs(v) || filepath.Clean(v) != v || v == "/" || strings.IndexFunc(v, unicode.IsControl) >= 0 {
			return fmt.Errorf("the value must be an absolute path, clean, without control characters")
		}
	default:
		if strings.IndexFunc(v, unicode.IsControl) >= 0 {
			return fmt.Errorf("the value must be one line without control characters")
		}
	}
	return nil
}

// Check validates values for all settings of the recipe: no unknown key, every required one present, each value
// of its kind. It returns the values with the defaults filled in. Secrets are validated like the rest but the
// caller keeps them apart with SplitSecrets.
func (r Recipe) Check(values map[string]string) (map[string]string, error) {
	out := map[string]string{}
	known := map[string]bool{}
	for _, s := range r.Settings {
		known[s.Key] = true
		v, given := values[s.Key]
		if !given || v == "" {
			v = s.Default
		}
		if v == "" {
			// A secret is not part of the values the actions see; RequireSecrets checks it where it is read.
			if s.Required && !s.Secret() {
				return nil, fmt.Errorf("the setting %s is required", s.Key)
			}
			continue
		}
		if err := s.check(v); err != nil {
			return nil, fmt.Errorf("the setting %s: %w", s.Key, err)
		}
		out[s.Key] = v
	}
	for k := range values {
		if !known[k] {
			return nil, fmt.Errorf("%s has no setting %q", r.Name, k)
		}
	}
	if r.Together != nil {
		if err := r.Together(out); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// RequireSecrets checks the secret values: each given one is valid and each required one is there.
func (r Recipe) RequireSecrets(secret map[string]string) error {
	for _, s := range r.Settings {
		if !s.Secret() {
			continue
		}
		v := secret[s.Key]
		if v == "" && s.Required {
			return fmt.Errorf("the setting %s is required", s.Key)
		}
		if v != "" {
			if err := s.check(v); err != nil {
				return fmt.Errorf("the setting %s: %w", s.Key, err)
			}
		}
	}
	return nil
}

// CheckSecrets validates secret values that are about to be stored: each key is a secret setting of the recipe
// and each value fits its kind. Unlike RequireSecrets it does not ask for the required ones.
func (r Recipe) CheckSecrets(secret map[string]string) error {
	for k, v := range secret {
		i := slices.IndexFunc(r.Settings, func(s Setting) bool { return s.Key == k && s.Secret() })
		if i < 0 {
			return fmt.Errorf("%s has no secret setting %q", r.Name, k)
		}
		if v == "" {
			return fmt.Errorf("the setting %s is empty", k)
		}
		if err := r.Settings[i].check(v); err != nil {
			return fmt.Errorf("the setting %s: %w", k, err)
		}
	}
	return nil
}

// SplitSecrets separates the secret values, for the vault, from the rest, for the state file.
func (r Recipe) SplitSecrets(values map[string]string) (plain, secret map[string]string) {
	plain, secret = map[string]string{}, map[string]string{}
	for _, s := range r.Settings {
		if v, ok := values[s.Key]; ok {
			if s.Secret() {
				secret[s.Key] = v
			} else {
				plain[s.Key] = v
			}
		}
	}
	return plain, secret
}

// SecretStore is the part of the vault of the host service that recipes use.
type SecretStore interface {
	Set(name, value string) error
	Value(name string) (string, error)
}

// SecretName is the name under which the secret setting key of the recipe lives in the vault.
func SecretName(recipe, key string) string { return "recipe-" + recipe + "-" + key }

// StoreSecrets writes the secret settings and made secrets into the vault; the values appear in no error.
func (r Recipe) StoreSecrets(store SecretStore, secret map[string]string) error {
	for _, k := range slices.Sorted(maps.Keys(secret)) {
		if r.IsVaultKey(k) {
			if err := store.Set(SecretName(r.Name, k), secret[k]); err != nil {
				return fmt.Errorf("store the secret %s: %w", k, err)
			}
		}
	}
	return nil
}
