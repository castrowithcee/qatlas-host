package cli

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func TestRecipeVaultSendsTheKeyToTheHostServiceAndRefusesALockedVault(t *testing.T) {
	state := control.VaultOpen
	var set control.SoftwareSecretsSetArgs
	var del control.SoftwareSecretsDeleteArgs
	startFakeHostService(t, fakeHandlers{
		control.VaultStatusCommand: func(json.RawMessage) any { return control.VaultStatusResult{State: state} },
		control.SoftwareSecretsSetCommand: func(raw json.RawMessage) any {
			_ = json.Unmarshal(raw, &set)
			return struct{}{}
		},
		control.SoftwareSecretsDeleteCommand: func(raw json.RawMessage) any {
			_ = json.Unmarshal(raw, &del)
			return struct{}{}
		},
	})
	ctx, v, key := context.Background(), hostRecipeVault{}, rand.Text()
	if err := v.Ready(ctx); err != nil {
		t.Fatal(err)
	}
	if err := v.Store(ctx, "crowdsec", "lapi-reader-key", key); err != nil || set.Recipe != "crowdsec" || set.Secrets["lapi-reader-key"] != key {
		t.Fatalf("store: %v %+v", err, set.Recipe)
	}
	if err := v.Delete(ctx, "crowdsec", "lapi-reader-key"); err != nil || del.Recipe != "crowdsec" || len(del.Keys) != 1 || del.Keys[0] != "lapi-reader-key" {
		t.Fatalf("delete: %v %+v", err, del)
	}
	state = control.VaultLocked
	if err := v.Ready(ctx); err == nil || !strings.Contains(err.Error(), "qhost vault unlock") {
		t.Fatalf("locked: %v", err)
	}
}
