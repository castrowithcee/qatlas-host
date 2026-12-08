package hostservice

import (
	"crypto/rand"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/hostvault"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
)

func startSoftware(t *testing.T, peer *atomic.Uint32) env {
	t.Helper()
	reg, err := recipes.NewRegistry("demo-pkg")
	if err != nil {
		t.Fatal(err)
	}
	return startCfg(t, func(net.Conn) (uint32, error) { return peer.Load(), nil }, func(_ string, c *Config) {
		c.vaultWorkFactor, c.recipes = 10, reg
	})
}

func TestSoftwareSecretsGoToTheVaultOnlyAndOnlyForSecretSettingsOfRecipes(t *testing.T) {
	var peer atomic.Uint32
	e := startSoftware(t, &peer)
	value := rand.Text()
	set := func(recipeName string, secrets map[string]string) error {
		return e.do(control.SoftwareSecretsSetCommand, control.SoftwareSecretsSetArgs{Recipe: recipeName, Secrets: secrets}, nil)
	}
	for uid, code := range map[uint32]string{4100: control.CodeNotRoot, 4102: control.CodeNotAdmin} {
		peer.Store(uid)
		wantCode(t, set("test-tool", map[string]string{"token": value}), code)
	}
	peer.Store(0)
	wantCode(t, set("nope", map[string]string{"token": value}), control.CodeInvalid)
	wantCode(t, set("test-tool", map[string]string{"mode": "loud"}), control.CodeInvalid)
	wantCode(t, set("test-tool", map[string]string{"other": value}), control.CodeInvalid)
	wantCode(t, set("test-tool", nil), control.CodeInvalid)
	// The name of a credential is no recipe, and a key cannot reach another credential name.
	wantCode(t, set("test-tool-token", map[string]string{"x": value}), control.CodeInvalid)

	if err := set("test-tool", map[string]string{"token": value}); err != nil {
		t.Fatal(err)
	}
	err := filepath.WalkDir(LogDir(e.stateDir), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		noSecret(t, "the action log "+path, string(data), value)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	noSecret(t, "the service log", e.logs.String(), value)
	e.stop()
	creds, err := hostvault.Open(e.stateDir, (&redact.Redactor{}).Add, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := creds.Value(recipe.SecretName("test-tool", "token")); err != nil || got != value {
		t.Fatalf("the vault holds %q, %v", got, err)
	}
}
