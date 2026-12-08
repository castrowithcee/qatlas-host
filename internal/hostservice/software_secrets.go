package hostservice

import (
	"errors"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/credentials"
)

// softwareSecretsSet stores secret settings of a registered recipe in the vault under recipe.SecretName. It
// takes no other name, and no value reaches an answer, the action log or the service log.
func (s *server) softwareSecretsSet(c *call) (any, error) {
	var a control.SoftwareSecretsSetArgs
	if err := decodeArgs(c.args, &a); err != nil {
		return nil, err
	}
	rec, ok := s.recipes.Get(a.Recipe)
	if !ok {
		return nil, control.NewError(control.CodeInvalid, s.recipes.Unknown(a.Recipe).Error())
	}
	if len(a.Secrets) == 0 {
		return nil, control.NewError(control.CodeInvalid, "give at least one secret setting")
	}
	if err := rec.CheckSecrets(a.Secrets); err != nil {
		return nil, control.NewError(control.CodeInvalid, err.Error())
	}
	store, err := s.vaultStore()
	if err != nil {
		return nil, err
	}
	if err := rec.StoreSecrets(store, a.Secrets); err != nil {
		switch {
		case errors.Is(err, credentials.ErrLocked):
			return nil, errVaultLocked
		case errors.Is(err, credentials.ErrInvalidValue), errors.Is(err, credentials.ErrInvalidName):
			return nil, control.NewError(control.CodeInvalid, err.Error())
		}
		s.log.Error("a secret setting of a recipe not stored", "recipe", a.Recipe, "error", err)
		return nil, control.NewError(control.CodeInternal, "the secret setting cannot be stored; see the log of the host service")
	}
	return struct{}{}, nil
}
