package recipe

import (
	"errors"
	"fmt"
	"regexp"
	"slices"

	"github.com/castrowithcee/qatlas-kit/tui"
)

// The bouncer of qhost in the local API of CrowdSec and the key of the recipe under which its API key lives in the
// vault (SecretName).
const (
	CrowdSecReaderBouncer = "qhost-reader"
	CrowdSecReaderKey     = "lapi-reader-key"
)

// CrowdSecReader registers the bouncer CrowdSecReaderBouncer with the local API of CrowdSec when the recipe is
// installed and keeps its API key in the vault under SecretName(recipe, CrowdSecReaderKey); qhost reads the
// decisions with it. It is a block of its own because cscli makes the key: the host change reads it from the
// output of cscli and hands it to the vault, so it is never an argument, a file, a setting or shown. Removing the
// recipe and the undo delete the bouncer and the vault entry.
type CrowdSecReader struct{}

func (CrowdSecReader) validate() error { return nil }
func (CrowdSecReader) files() []string { return nil }
func (CrowdSecReader) render(Recipe, string, map[string]string) ([]RenderedFile, error) {
	return nil, nil
}
func (CrowdSecReader) madeSecret() string { return CrowdSecReaderKey }

// crowdsecCollections maps a choice of a CrowdSecCollections setting to the collections of the CrowdSec Hub it
// installs. ssh needs only crowdsecurity/sshd: crowdsecurity/linux, which the package sets up itself, holds it.
var crowdsecCollections = map[string][]string{"ssh": {"crowdsecurity/sshd"}}

var hubName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*/[a-z0-9][a-z0-9_-]*$`)

// CrowdSecCollections installs the collections of the CrowdSec Hub that the choice setting Setting names, from a
// fixed table in the binary, with cscli; no setting reaches cscli as a name of its own.
type CrowdSecCollections struct{ Setting string }

func (CrowdSecCollections) validate() error {
	for _, names := range crowdsecCollections {
		for _, n := range names {
			if !hubName.MatchString(n) {
				return fmt.Errorf("%q is not a name of the CrowdSec Hub", n)
			}
		}
	}
	return nil
}
func (CrowdSecCollections) files() []string { return nil }
func (CrowdSecCollections) render(Recipe, string, map[string]string) ([]RenderedFile, error) {
	return nil, nil
}

func (c CrowdSecCollections) check(r Recipe) error {
	i := slices.IndexFunc(r.Settings, func(s Setting) bool { return s.Key == c.Setting })
	if i < 0 || r.Settings[i].Kind != tui.FieldChoice {
		return errors.New("the collections need a choice setting of the recipe")
	}
	for _, choice := range r.Settings[i].Choices {
		if len(crowdsecCollections[choice]) == 0 {
			return fmt.Errorf("the choice %q names no collections", choice)
		}
	}
	return nil
}

// Collections returns the collections of the choice in the checked values of the recipe.
func (c CrowdSecCollections) Collections(values map[string]string) []string {
	return slices.Clone(crowdsecCollections[values[c.Setting]])
}

// IsCrowdSecCollection says whether name is a collection of the fixed table, as a recorded state must name.
func IsCrowdSecCollection(name string) bool {
	for _, names := range crowdsecCollections {
		if slices.Contains(names, name) {
			return true
		}
	}
	return false
}

// madeSecret is a step that makes a secret on the host itself; the host change keeps it in the vault under
// SecretName(recipe, key).
type madeSecret interface{ madeSecret() string }

// MadeSecrets lists the keys of the secrets that steps of the recipe make on the host. They are no settings: a
// person never gives them.
func (r Recipe) MadeSecrets() []string {
	var out []string
	for _, s := range r.Steps {
		if m, ok := s.(madeSecret); ok {
			out = append(out, m.madeSecret())
		}
	}
	return out
}

// IsVaultKey says whether key names a secret of the recipe in the vault: a secret setting or a made secret.
func (r Recipe) IsVaultKey(key string) bool {
	return slices.Contains(r.MadeSecrets(), key) || slices.ContainsFunc(r.Settings, func(s Setting) bool { return s.Key == key && s.Secret() })
}

// CheckStoredSecrets validates secrets that are about to be stored in the vault: the secret settings as
// CheckSecrets does, and a made secret as one line of text. The error never holds a value.
func (r Recipe) CheckStoredSecrets(secret map[string]string) error {
	for k, v := range secret {
		if !slices.Contains(r.MadeSecrets(), k) {
			if err := r.CheckSecrets(map[string]string{k: v}); err != nil {
				return err
			}
		} else if v == "" || (Setting{Kind: tui.FieldMasked}).checkKind(v) != nil {
			return fmt.Errorf("the secret %s is not one line of text", k)
		}
	}
	return nil
}
