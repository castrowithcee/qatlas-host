package hostchange

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// The CrowdSec steps of a recipe. The read access of qhost is a bouncer of its own in the local API of CrowdSec: a
// built-in step runs cscli, which makes the API key and prints it, reads it from the standard output and hands it
// to the vault of the host service in this process. The key is never an argument, a file, a journal state or an
// output, and the runner never sees it. The collections come from a fixed table and go through cscli as shown.
const (
	partCrowdSecReader       = "crowdsec-reader"
	partCrowdSecCollections  = "crowdsec-collections"
	stepCrowdSecReaderAdd    = "crowdsec-reader-add"
	stepCrowdSecReaderDelete = "crowdsec-reader-delete"
	crowdsecUnit             = "crowdsec.service"
	cscliTimeout             = 60 * time.Second
)

var (
	readerAddArgv    = []string{"cscli", "bouncers", "add", recipe.CrowdSecReaderBouncer, "-o", "raw"}
	readerDeleteArgv = []string{"cscli", "bouncers", "delete", recipe.CrowdSecReaderBouncer}
	// readerKeyForm is the form of a key cscli makes; anything else is not taken as a key.
	readerKeyForm = regexp.MustCompile(`^[A-Za-z0-9+/=_.-]{16,256}$`)
)

// RecipeVault is the vault of the host service as recipe steps use it for a secret they make on the host.
type RecipeVault interface {
	// Ready refuses when a secret cannot be stored now, for example because the vault is locked.
	Ready(ctx context.Context) error
	Store(ctx context.Context, recipe, key, value string) error
	Delete(ctx context.Context, recipe, key string) error
}

type recipeVaultKey struct{}

func withRecipeVault(ctx context.Context, v RecipeVault) context.Context {
	if v == nil {
		return ctx
	}
	return context.WithValue(ctx, recipeVaultKey{}, v)
}

func recipeVaultOf(ctx context.Context) RecipeVault {
	v, _ := ctx.Value(recipeVaultKey{}).(RecipeVault)
	return v
}

// cscli runs cscli and returns its standard output and standard error apart; tests replace it.
var cscli = func(ctx context.Context, args ...string) (stdout, stderr []byte, err error) {
	ctx, cancel := context.WithTimeout(ctx, cscliTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "cscli", args...)
	cmd.Env = []string{"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin", "LC_ALL=C"}
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err = cmd.Run()
	return out.Bytes(), errOut.Bytes(), err
}

// cscliFailure describes a failed cscli call by its standard error, with hide (a key it may have printed) taken out.
func cscliFailure(argv []string, stderr []byte, err error, hide []byte) error {
	tail := strings.TrimSpace(string(stderr))
	if h := bytes.TrimSpace(hide); len(h) > 0 {
		tail = strings.ReplaceAll(tail, string(h), DefaultSecretLabel)
	}
	if len(tail) > 400 {
		tail = tail[:400] + "..."
	}
	return fmt.Errorf("'%s' failed: %v: %s", strings.Join(argv, " "), err, tail)
}

// recipeReaderState is the journal state of a reader part: the recipe and whether the part registered the bouncer.
type recipeReaderState struct {
	Recipe     string `json:"recipe"`
	Registered bool   `json:"registered,omitempty"`
}

func readerCommand(step, name string, argv []string) []Command {
	return []Command{{Argv: append([]string{step, name}, argv...), Builtin: true}}
}

// readerPart registers the bouncer of qhost when the recipe is installed. The capture refuses before anything
// changes when the vault cannot take the key.
func readerPart(rec recipe.Recipe) recipePart {
	vaultName := recipe.SecretName(rec.Name, recipe.CrowdSecReaderKey)
	return recipePart{partCrowdSecReader, Plan{
		Sentence: fmt.Sprintf("Give qhost its own read access to the local API of CrowdSec: qhost runs '%s', reads the API key that cscli "+
			"prints and hands it straight to the vault of the host service as %s, from where qhost reads the blocks of CrowdSec. The key is "+
			"never an argument, never written to a file and never shown or logged. A bouncer %s left from an earlier install is deleted "+
			"first, because nobody knows its key anymore.", strings.Join(readerAddArgv, " "), vaultName, recipe.CrowdSecReaderBouncer),
		Commands: readerCommand(stepCrowdSecReaderAdd, rec.Name, readerAddArgv),
		Capture: func(ctx context.Context) (json.RawMessage, error) {
			v := recipeVaultOf(ctx)
			if v == nil {
				return nil, Refusef("%s keeps the read key of qhost in the vault of the host service, which this run cannot reach", rec.Title.EN)
			}
			if err := v.Ready(ctx); err != nil {
				return nil, Refusef("%s keeps the read key of qhost in the vault of the host service, which cannot take it now: %v", rec.Title.EN, err)
			}
			return json.Marshal(recipeReaderState{Recipe: rec.Name, Registered: true})
		},
		Check: func(ctx context.Context) error {
			if ok, err := readerRegistered(ctx); err != nil || !ok {
				return errors.Join(err, fmt.Errorf("the bouncer %s is not registered after the change", recipe.CrowdSecReaderBouncer))
			}
			return nil
		},
	}}
}

// readerRemovePart deletes the bouncer of qhost and its key when qhost installed the recipe. An undo of the
// removal cannot bring the key back; a new install makes a new one.
func readerRemovePart(rec recipe.Recipe, run *recipeRun) recipePart {
	del := readerCommand(stepCrowdSecReaderDelete, rec.Name, readerDeleteArgv)
	return recipePart{partCrowdSecReader, Plan{
		Sentence: readerDeleteSentence(rec.Name),
		Commands: del,
		Resolve: func(context.Context) ([]Command, error) {
			if run.installedByQhost() {
				return del, nil
			}
			return nil, nil
		},
		Capture: func(context.Context) (json.RawMessage, error) {
			return json.Marshal(recipeReaderState{Recipe: rec.Name})
		},
	}}
}

func readerDeleteSentence(name string) string {
	return fmt.Sprintf("Take the read access of qhost to CrowdSec away, if qhost installed it: '%s', then the key %s in the vault of the host "+
		"service. A bouncer that is gone already counts as deleted. If the vault cannot be reached, its entry stays; it opens nothing anymore "+
		"and the next install replaces it.", strings.Join(readerDeleteArgv, " "), recipe.SecretName(name, recipe.CrowdSecReaderKey))
}

func inverseReader(ps recipePartState) (Plan, error) {
	var st recipeReaderState
	if err := decodeState(ps.State, &st); err != nil {
		return Plan{}, err
	}
	if !st.Registered {
		return Plan{}, nil
	}
	if !recipe.NamePattern.MatchString(st.Recipe) {
		return Plan{}, errors.New("the recorded state names no recipe")
	}
	return Plan{Sentence: readerDeleteSentence(st.Recipe), Commands: readerCommand(stepCrowdSecReaderDelete, st.Recipe, readerDeleteArgv)}, nil
}

// runCrowdSecStep runs a built-in reader step; its arguments are the recipe and the fixed cscli command.
func runCrowdSecStep(ctx context.Context, c Command) error {
	if len(c.Argv) >= 2 && recipe.NamePattern.MatchString(c.Argv[1]) {
		switch argv := c.Argv[2:]; {
		case c.Argv[0] == stepCrowdSecReaderAdd && slices.Equal(argv, readerAddArgv):
			return addReader(ctx, c.Argv[1])
		case c.Argv[0] == stepCrowdSecReaderDelete && slices.Equal(argv, readerDeleteArgv):
			return deleteReader(ctx, c.Argv[1])
		}
	}
	return fmt.Errorf("built-in step %s has the wrong arguments", c.Argv[0])
}

func addReader(ctx context.Context, name string) error {
	v := recipeVaultOf(ctx)
	if v == nil {
		return errors.New("the vault of the host service cannot be reached from this run, so the read key would have nowhere to go")
	}
	if err := dropReader(ctx); err != nil {
		return err
	}
	out, errOut, err := cscli(ctx, readerAddArgv[1:]...)
	defer clear(out)
	if err != nil {
		return cscliFailure(readerAddArgv, errOut, err, out)
	}
	key := string(bytes.TrimSpace(out))
	if !readerKeyForm.MatchString(key) {
		return fmt.Errorf("'%s' printed no API key of the expected form", strings.Join(readerAddArgv, " "))
	}
	if err := v.Store(ctx, name, recipe.CrowdSecReaderKey, key); err != nil {
		return fmt.Errorf("store the read key in the vault of the host service: %w", err)
	}
	return nil
}

// deleteReader deletes the bouncer and, as far as the vault can be reached, its key there. A failure of the vault
// does not stop it: once the bouncer is gone, the key opens nothing.
func deleteReader(ctx context.Context, name string) error {
	if err := dropReader(ctx); err != nil {
		return err
	}
	if v := recipeVaultOf(ctx); v != nil {
		_ = v.Delete(ctx, name, recipe.CrowdSecReaderKey)
	}
	return nil
}

// dropReader deletes the bouncer of qhost if it is registered.
func dropReader(ctx context.Context) error {
	ok, err := readerRegistered(ctx)
	if err != nil || !ok {
		return err
	}
	if _, errOut, err := cscli(ctx, readerDeleteArgv[1:]...); err != nil {
		return cscliFailure(readerDeleteArgv, errOut, err, nil)
	}
	return nil
}

// readerRegistered reads the bouncers from the database of CrowdSec. Without cscli there is no CrowdSec to ask,
// which counts as not registered.
func readerRegistered(ctx context.Context) (bool, error) {
	argv := []string{"cscli", "bouncers", "list", "-o", "json"}
	out, errOut, err := cscli(ctx, argv[1:]...)
	switch {
	case errors.Is(err, exec.ErrNotFound):
		return false, nil
	case err != nil:
		return false, cscliFailure(argv, errOut, err, nil)
	}
	var list []cscliItem
	if json.Unmarshal(out, &list) != nil {
		return false, fmt.Errorf("the output of '%s' is not the expected JSON", strings.Join(argv, " "))
	}
	return slices.ContainsFunc(list, func(b cscliItem) bool { return b.Name == recipe.CrowdSecReaderBouncer }), nil
}

// cscliItem is an entry of a list that cscli prints as JSON; only the name is read.
type cscliItem struct {
	Name string `json:"name"`
}
