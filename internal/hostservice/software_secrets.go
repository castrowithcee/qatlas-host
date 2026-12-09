package hostservice

import (
	"errors"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/credentials"
	"github.com/castrowithcee/qatlas-host/internal/hostvault"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// softwareSecretsSet stores secret settings and made secrets of a registered recipe in the vault under
// recipe.SecretName. It takes no other name, and no value reaches an answer, the action log or the service log.
func (s *server) softwareSecretsSet(c *call) (any, error) {
	var a control.SoftwareSecretsSetArgs
	if err := decodeArgs(c.args, &a); err != nil {
		return nil, err
	}
	rec, store, err := s.softwareVault(a.Recipe, len(a.Secrets))
	if err != nil {
		return nil, err
	}
	if err := rec.CheckStoredSecrets(a.Secrets); err != nil {
		return nil, control.NewError(control.CodeInvalid, err.Error())
	}
	if err := rec.StoreSecrets(store, a.Secrets); err != nil {
		return nil, s.softwareVaultFailure(a.Recipe, "stored", err)
	}
	return struct{}{}, nil
}

// softwareSecretsDelete removes secrets of a registered recipe from the vault; one that is not there counts as
// removed.
func (s *server) softwareSecretsDelete(c *call) (any, error) {
	var a control.SoftwareSecretsDeleteArgs
	if err := decodeArgs(c.args, &a); err != nil {
		return nil, err
	}
	rec, store, err := s.softwareVault(a.Recipe, len(a.Keys))
	if err != nil {
		return nil, err
	}
	for _, k := range a.Keys {
		if !rec.IsVaultKey(k) {
			return nil, control.NewError(control.CodeInvalid, rec.Name+" has no secret "+k)
		}
	}
	for _, k := range a.Keys {
		if err := store.Delete(recipe.SecretName(rec.Name, k)); err != nil && !errors.Is(err, credentials.ErrNotFound) {
			return nil, s.softwareVaultFailure(a.Recipe, "removed", err)
		}
	}
	return struct{}{}, nil
}

// softwareVault returns the recipe and the vault for a request that names n secrets.
func (s *server) softwareVault(name string, n int) (recipe.Recipe, *hostvault.Store, error) {
	rec, ok := s.recipes.Get(name)
	if !ok {
		return recipe.Recipe{}, nil, control.NewError(control.CodeInvalid, s.recipes.Unknown(name).Error())
	}
	if n == 0 {
		return recipe.Recipe{}, nil, control.NewError(control.CodeInvalid, "give at least one secret")
	}
	store, err := s.vaultStore()
	return rec, store, err
}

func (s *server) softwareVaultFailure(name, verb string, err error) error {
	switch {
	case errors.Is(err, credentials.ErrLocked):
		return errVaultLocked
	case errors.Is(err, credentials.ErrInvalidValue), errors.Is(err, credentials.ErrInvalidName):
		return control.NewError(control.CodeInvalid, err.Error())
	}
	s.log.Error("a secret of a recipe not "+verb, "recipe", name, "error", err)
	return control.NewError(control.CodeInternal, "the secret of the recipe cannot be "+verb+"; see the log of the host service")
}
