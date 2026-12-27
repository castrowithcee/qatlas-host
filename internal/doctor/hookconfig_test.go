package doctor

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	kit "github.com/castrowithcee/qatlas-kit/doctor"

	"github.com/castrowithcee/qatlas-host/internal/hookservice"
)

// hashOfNew is the hash of a fresh random secret, made at run time.
func hashOfNew(t *testing.T) string {
	t.Helper()
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func (f *fixture) hookConfigFile(listen string, hooks ...hookservice.Hook) {
	f.t.Helper()
	if hooks == nil {
		hooks = []hookservice.Hook{}
	}
	data, err := json.Marshal(hookservice.Config{Version: hookservice.ConfigVersion, Listen: listen, Hooks: hooks})
	if err != nil {
		f.t.Fatal(err)
	}
	f.write(hookservice.DefaultConfigPath, data, 0o644)
}

// setUpHookRepair is a receiver host whose repairs run for real below the root: the set-aside renames the file, the
// setup writes below the root, and the commands are recorded.
func (f *fixture) setUpHookRepair() *calls {
	c := f.setUpHook()
	f.env.Run = c.run
	f.env.Deploy.Chown = func(string, int, int) error { return nil }
	f.env.SetAside = func(_ context.Context, src, dst string) error {
		return os.Rename(filepath.Join(f.root, src), filepath.Join(f.root, dst))
	}
	return c
}

// noContent fails when a finding or its repair shows a hash.
func noContent(t *testing.T, f kit.Finding) {
	t.Helper()
	text := f.Cause + f.NextStep + f.Subject
	if f.Repair != nil {
		text += f.Repair.Summary + strings.Join(f.Repair.Display, "\n")
	}
	if strings.Contains(text, "sha256") {
		t.Errorf("finding %s shows a hash: %s", f.ID, text)
	}
}

func hookOf(id string, h string) hookservice.Hook {
	return hookservice.Hook{ID: id, Stack: "web", Instance: "system", Hash: h}
}

func TestHookConfigModeRepairKeepsTheFileAndRestarts(t *testing.T) {
	f := newFixture(t)
	c := f.setUpHookRepair()
	f.write(hookservice.DefaultConfigPath, []byte(`{"version":2,"listen":"127.0.0.1:8480","hooks":[]}`), 0o666)
	got, rep := f.repair("hook-config.file")
	noContent(t, got)
	if !strings.Contains(got.Cause, "mode is 0666 instead of 0644") {
		t.Errorf("cause %q", got.Cause)
	}
	if err := rep.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	all := strings.Join(*c, "\n")
	if !strings.Contains(all, "chmod 0644 ") || !strings.Contains(all, "chown -h root:qhost-hook ") ||
		!strings.HasSuffix(all, "systemctl restart qhost-hook") {
		t.Errorf("commands %v", *c)
	}
}

func TestHookConfigOwnerRepair(t *testing.T) {
	f := newFixture(t)
	c := f.setUpHookRepair()
	f.env.LookupUser = func(string) (uint32, error) { return uint32(os.Getuid()) + 1, nil }
	got, rep := f.repair("hook-config.file")
	if !strings.Contains(got.Cause, "owner is uid") || strings.Contains(got.Cause, "mode") {
		t.Errorf("cause %q", got.Cause)
	}
	if err := rep.Run(context.Background()); err != nil || !strings.Contains(strings.Join(*c, "\n"), "chown -h root:qhost-hook ") {
		t.Errorf("commands %v, error %v", *c, err)
	}
}

func TestHookConfigLinkIsReportedAndNeverFollowed(t *testing.T) {
	f := newFixture(t)
	f.setUpHookRepair()
	f.write("/elsewhere.json", []byte("untouched"), 0o666)
	full := filepath.Join(f.root, hookservice.DefaultConfigPath)
	if err := os.Remove(full); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(f.root, "elsewhere.json"), full); err != nil {
		t.Fatal(err)
	}
	got := f.want("hook-config.type", kit.SeverityError)
	if got.Repair != nil || strings.Contains(got.Cause+got.NextStep, "elsewhere") {
		t.Errorf("finding %+v", got)
	}
	if _, ok := f.run().Find("hook-config.file"); ok {
		t.Error("the owner and mode of the link target are checked")
	}
	if data, _ := os.ReadFile(filepath.Join(f.root, "elsewhere.json")); string(data) != "untouched" {
		t.Errorf("the target changed: %q", data)
	}
	if fi, err := os.Stat(filepath.Join(f.root, "elsewhere.json")); err != nil || fi.Mode().Perm() != 0o666 {
		t.Errorf("the mode of the target changed: %v %v", fi, err)
	}
}

func TestHookConfigTooLargeIsSetAsideWithTheListOfHooks(t *testing.T) {
	f := newFixture(t)
	c := f.setUpHookRepair()
	f.hookConfigFile("127.0.0.1:8480", hookOf("h-0a1b2c3d", hashOfNew(t)), hookOf("h-1a1b2c3d", hashOfNew(t)))
	full := filepath.Join(f.root, hookservice.DefaultConfigPath)
	fh, err := os.OpenFile(full, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fh.Write([]byte(strings.Repeat(" ", hookservice.MaxConfigBytes))); err != nil {
		t.Fatal(err)
	}
	_ = fh.Close()
	got, rep := f.repair("hook-config.size")
	noContent(t, got)
	if !strings.Contains(rep.Summary, "h-0a1b2c3d (web, system)") || !strings.Contains(rep.Summary, "h-1a1b2c3d") {
		t.Errorf("summary %q", rep.Summary)
	}
	if err := rep.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(full + ".aside-" + strings.Split(rep.Display[0], ".aside-")[1][:len(asideStamp)]); err != nil {
		t.Errorf("the file is not kept: %v", err)
	}
	data, err := os.ReadFile(full)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := hookservice.ParseConfig(full, data)
	if err != nil || len(cfg.Hooks) != 0 {
		t.Errorf("new file %+v, error %v", cfg, err)
	}
	if !strings.HasSuffix(strings.Join(*c, "\n"), "systemctl restart qhost-hook") {
		t.Errorf("commands %v", *c)
	}
	f.want("hook-config", kit.SeverityOK)
}

func TestHookConfigDamagedOrRefusedIsSetAside(t *testing.T) {
	for name, content := range map[string]string{"damaged": `{"version":2,"listen":`, "newer format": `{"version":9}`, "repeated id": ""} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			c := f.setUpHookRepair()
			if name == "repeated id" {
				h := hookOf("h-0a1b2c3d", hashOfNew(t))
				h2 := hookOf("h-0a1b2c3d", hashOfNew(t))
				f.hookConfigFile("127.0.0.1:8480", h, h2)
			} else {
				f.write(hookservice.DefaultConfigPath, []byte(content), 0o644)
			}
			got, rep := f.repair("hook-config.valid")
			noContent(t, got)
			if err := rep.Run(context.Background()); err != nil {
				t.Fatal(err)
			}
			f.want("hook-config", kit.SeverityOK)
			if !strings.HasSuffix(strings.Join(*c, "\n"), "systemctl restart qhost-hook") {
				t.Errorf("commands %v", *c)
			}
			if _, ok := f.run().Find("deploy-stored"); ok {
				t.Error("the stored state of the deploy service reports the file as well")
			}
		})
	}
}

func TestHookConfigSharedHashRemovesAllOfThemAndNamesThem(t *testing.T) {
	f := newFixture(t)
	c := f.setUpHookRepair()
	shared := hashOfNew(t)
	keep := hookOf("h-2a1b2c3d", hashOfNew(t))
	f.hookConfigFile("127.0.0.1:8480", hookOf("h-0a1b2c3d", shared), keep, hookOf("h-1a1b2c3d", shared))
	got, rep := f.repair("hook-config.shared")
	noContent(t, got)
	if !strings.Contains(got.Cause, "h-0a1b2c3d, h-1a1b2c3d") || strings.Contains(got.Cause, "h-2a1b2c3d") {
		t.Errorf("cause %q", got.Cause)
	}
	if err := rep.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	full := filepath.Join(f.root, hookservice.DefaultConfigPath)
	data, _ := os.ReadFile(full)
	cfg, err := hookservice.ParseConfig(full, data)
	if err != nil || len(cfg.Hooks) != 1 || cfg.Hooks[0] != keep {
		t.Fatalf("after the repair %+v, error %v", cfg, err)
	}
	if !strings.HasSuffix(strings.Join(*c, "\n"), "systemctl restart qhost-hook") {
		t.Errorf("commands %v", *c)
	}
	f.want("hook-config", kit.SeverityOK)
}

func TestHookConfigMissingIsWrittenBySetup(t *testing.T) {
	f := newFixture(t)
	f.setUpHookRepair()
	full := filepath.Join(f.root, hookservice.DefaultConfigPath)
	if err := os.Remove(full); err != nil {
		t.Fatal(err)
	}
	_, rep := f.repair("hook-config.missing")
	if err := rep.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	f.want("hook-config", kit.SeverityOK)
}

func TestHookConfigIsNotCheckedWithoutTheReceiver(t *testing.T) {
	f := newFixture(t)
	if _, ok := f.run().Find("hook-config"); ok {
		t.Error("the check runs on a host without the receiver")
	}
}

func TestHookConfigNeedsRoot(t *testing.T) {
	f := newFixture(t)
	f.setUpHook()
	f.root0 = false
	if got, ok := f.run().Find("hook-config"); !ok || got.Severity != kit.SeverityUnchecked {
		t.Errorf("finding %+v, found %v", got, ok)
	}
}
