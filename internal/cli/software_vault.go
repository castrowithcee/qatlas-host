package cli

import (
	"context"
	"errors"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

// hostRecipeVault is the vault of the host service for the secrets that recipe steps make while a change runs as
// root: the value goes from this process to the service in the arguments of a request and nowhere else.
type hostRecipeVault struct{}

func (hostRecipeVault) Ready(ctx context.Context) error {
	var st control.VaultStatusResult
	if err := hostVaultCall(ctx, control.VaultStatusCommand, struct{}{}, &st); err != nil {
		return err
	}
	if st.State == control.VaultLocked {
		return errors.New("the vault is locked; open it with 'qhost vault unlock' and run the change again")
	}
	return nil
}

func (hostRecipeVault) Store(ctx context.Context, recipe, key, value string) error {
	return hostVaultCall(ctx, control.SoftwareSecretsSetCommand, control.SoftwareSecretsSetArgs{Recipe: recipe, Secrets: map[string]string{key: value}}, nil)
}

func (hostRecipeVault) Delete(ctx context.Context, recipe, key string) error {
	return hostVaultCall(ctx, control.SoftwareSecretsDeleteCommand, control.SoftwareSecretsDeleteArgs{Recipe: recipe, Keys: []string{key}}, nil)
}

func hostVaultCall(ctx context.Context, command string, args, result any) error {
	err := call(ctx, hostEndpoint(), command, args, result)
	if errors.Is(err, client.ErrNotRunning) {
		return errors.New("the host service is not running; start it with 'sudo systemctl start qhost' and run the change again")
	}
	return err
}
