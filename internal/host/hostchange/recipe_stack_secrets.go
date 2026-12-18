package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

const (
	partStackSecrets = "stack-secrets"
	stepStackSecrets = "stack-secrets"
)

// secretEnvKey is the name of a secret setting as a variable of secrets.env.
func secretEnvKey(key string) string { return strings.ToUpper(strings.ReplaceAll(key, "-", "_")) }

// stackSecretsPart hands the secret settings of a container recipe to the deploy service, which writes them to
// secrets.env of the stack and starts a run. The values reach the step only through the context of this process
// and its standard input, never an argument or the journal. There is no part for a recipe without a secret.
func stackSecretsPart(rec recipe.Recipe) (recipePart, bool) {
	if !slices.ContainsFunc(rec.Settings, recipe.Setting.Secret) {
		return recipePart{}, false
	}
	command := func(secret []byte) Command {
		return Command{Argv: []string{stepStackSecrets, rec.Name}, Builtin: true, Secret: secret, SecretLabel: "<secret settings>"}
	}
	return recipePart{partStackSecrets, Plan{
		Sentence: "If secret settings are given, let the deploy service write them to secrets.env of the stack, which Git never " +
			"holds, and start a run so that the stack uses them. Their values are never shown or logged.",
		Commands: []Command{command([]byte("{}"))},
		Resolve: func(ctx context.Context) ([]Command, error) {
			given := givenSecrets(ctx, rec)
			if len(given) == 0 {
				return nil, nil
			}
			raw, err := json.Marshal(given)
			return []Command{command(raw)}, err
		},
	}}, true
}

// givenSecrets are the secret settings of the recipe that this process was given, by key.
func givenSecrets(ctx context.Context, rec recipe.Recipe) map[string]string {
	given := map[string]string{}
	for _, s := range rec.Settings {
		if !s.Secret() {
			continue
		}
		if v := recipeSecret(ctx, s.Key); v != "" {
			given[s.Key] = v
		}
	}
	return given
}

// setStackSecrets writes the given secrets into secrets.env of the stack and starts a run.
func setStackSecrets(ctx context.Context, name string, raw []byte) error {
	var given map[string]string
	if err := json.Unmarshal(raw, &given); err != nil || len(given) == 0 {
		return errors.New("the secret settings are not usable")
	}
	keys := make([]string, 0, len(given))
	for k := range given {
		if !recipe.NamePattern.MatchString(k) || given[k] == "" {
			return errors.New("a secret setting has a key or a value that is not usable")
		}
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		if err := stackService.SetSecret(ctx, name, secretEnvKey(k), given[k]); err != nil {
			return fmt.Errorf("write the secret setting %s to secrets.env of %s: %w", k, name, err)
		}
	}
	return stackService.Deploy(ctx, name)
}
