package hostchange

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func stubCaddyReload(t *testing.T, err error) *[]string {
	t.Helper()
	var dirs []string
	old := caddyReload
	caddyReload = func(_ context.Context, dir string) error { dirs = append(dirs, dir); return err }
	t.Cleanup(func() { caddyReload = old })
	return &dirs
}

func TestRouteAddWritesCaddyFileAndReloadsOnce(t *testing.T) {
	w := newRouteWorld(t, false)
	if err := os.MkdirAll(filepath.Join(w.f.root, "caddy"), 0o750); err != nil {
		t.Fatal(err)
	}
	reloads := stubCaddyReload(t, nil)
	w.mustApply(ActionRouteAdd, appHost, "acme", "stack", "shop", "web", "8080")
	const file = "caddy/routes/qhost-app.example.org.caddy"
	data, _ := os.ReadFile(filepath.Join(w.f.root, file))
	if !strings.Contains(string(data), "app.example.org {\n\treverse_proxy http://web.shop.qhost:8080\n}") {
		t.Errorf("file:\n%s", data)
	}
	if len(*reloads) != 1 || (*reloads)[0] != filepath.Join(w.f.root, "caddy") {
		t.Errorf("reloads %v", *reloads)
	}
	if _, ok := w.f.committed[file]; !ok || w.has("traefik") {
		t.Errorf("committed %v", w.f.committed)
	}
	w.mustApply(ActionRouteSync)
	if len(*reloads) != 1 {
		t.Errorf("a sync that changes nothing reloaded: %v", *reloads)
	}
	w.mustApply(ActionRouteRemove, appHost)
	if w.has(file) || len(*reloads) != 2 {
		t.Errorf("remove: file kept %v, reloads %v", w.has(file), *reloads)
	}
}

func TestRouteWritesBothProxiesWhileBothAreInstalled(t *testing.T) {
	w := newRouteWorld(t, true)
	if err := os.MkdirAll(filepath.Join(w.f.root, "caddy"), 0o750); err != nil {
		t.Fatal(err)
	}
	stubCaddyReload(t, nil)
	w.mustApply(ActionRouteAdd, appHost, "internal", "stack", "shop", "web", "8080")
	if !w.has(appFile) || !w.has("caddy/routes/qhost-app.example.org.caddy") || !w.has(overrideFile) || !w.has("caddy/compose.override.yaml") {
		t.Error("a proxy lacks its files")
	}
}

func TestRouteAddFailsWhenCaddyCannotReload(t *testing.T) {
	w := newRouteWorld(t, false)
	if err := os.MkdirAll(filepath.Join(w.f.root, "caddy"), 0o750); err != nil {
		t.Fatal(err)
	}
	stubCaddyReload(t, errors.New("caddy reload failed"))
	if err := w.refused(ActionRouteAdd, appHost, "acme", "stack", "shop", "web", "8080"); err == nil {
		t.Fatal("a failed reload was not reported")
	}
}
