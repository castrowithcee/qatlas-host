package tui

import (
	"context"
	"sync"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The vault status of a fakeBackend lives beside it, as the host backup switch does.
var (
	vaultsMu sync.Mutex
	vaults   = map[*fakeBackend]control.VaultStatusResult{}
)

func (f *fakeBackend) setVault(res control.VaultStatusResult) {
	vaultsMu.Lock()
	defer vaultsMu.Unlock()
	vaults[f] = res
}

func (f *fakeBackend) VaultStatus(ctx context.Context) (control.VaultStatusResult, error) {
	if err := f.fail("vault", ""); err != nil {
		return control.VaultStatusResult{}, err
	}
	vaultsMu.Lock()
	defer vaultsMu.Unlock()
	res, ok := vaults[f]
	if !ok {
		return control.VaultStatusResult{State: control.VaultOpen}, nil
	}
	return res, nil
}
