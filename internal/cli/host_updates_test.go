package cli

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

func useUpdatesEnv(t *testing.T, osRelease string, files fstest.MapFS) {
	t.Helper()
	old := updatesEnv
	t.Cleanup(func() { updatesEnv = old })
	now := time.Date(2025, 3, 10, 12, 0, 0, 0, time.UTC)
	files["etc/os-release"] = &fstest.MapFile{Data: []byte(osRelease)}
	files["var/lib/apt/periodic/update-success-stamp"] = &fstest.MapFile{ModTime: now.Add(-3 * time.Hour)}
	updatesEnv = func() pkgmgr.Env {
		return pkgmgr.Env{FS: files, Now: func() time.Time { return now },
			Run: func(_ context.Context, name string, _ ...string) ([]byte, error) {
				if name == "apt" {
					return []byte("Listing...\nexampled/stable-security 2.0-1 amd64 [upgradable from: 1.0-1]\nsample/stable 1.2 amd64 [upgradable from: 1.1]\n"), nil
				}
				return []byte("The following packages have been kept back:\n  sample\n"), nil
			}}
	}
}

func TestHostUpdatesShowsSecurityHeldAgeAndReboot(t *testing.T) {
	useHostFixture(t, 0)
	useUpdatesEnv(t, "ID=debian\n", fstest.MapFS{"run/reboot-required": &fstest.MapFile{}})
	code, out, errOut := run(t, "host", "updates", "--output", "table")
	if code != 0 || errOut != "" {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	for _, want := range []string{"exampled 1.0-1 -> 2.0-1 (SECURITY)", "sample 1.1 -> 1.2 (held back: kept back)", "3 hours ago", "true"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
	for _, format := range []string{"json", "compact", "toon"} {
		if code, out, _ := run(t, "host", "updates", "--output", format); code != 0 || !strings.Contains(out, "exampled") {
			t.Errorf("%s: code %d, out %q", format, code, out)
		}
	}
}

func TestHostUpdatesWithoutBackendSaysSo(t *testing.T) {
	useHostFixture(t, 0)
	useUpdatesEnv(t, "ID=plan9\n", fstest.MapFS{})
	_, out, _ := run(t, "host", "updates", "--output", "table")
	if !strings.Contains(out, "not supported on this system yet") {
		t.Errorf("output:\n%s", out)
	}
}

func TestHostUpdatesWithoutAPackageListNamesTheSourceAndTheNextStep(t *testing.T) {
	useHostFixture(t, 0)
	useUpdatesEnv(t, "ID=rocky\n", fstest.MapFS{})
	read := updatesEnv
	updatesEnv = func() pkgmgr.Env {
		env := read()
		env.Run = func(_ context.Context, _ string, args ...string) ([]byte, error) {
			if args[0] != "--cacheonly" {
				return nil, nil
			}
			return nil, errors.New("dnf: exit status 1: Error: Cache-only enabled but no cache for 'demo-baseos'")
		}
		return env
	}
	code, out, errOut := run(t, "host", "updates", "--output", "json")
	if code != 0 || errOut != "" || !strings.Contains(out, `"list_missing":"demo-baseos"`) || strings.Contains(out, `"updates"`) ||
		!strings.Contains(out, "sudo qhost host apply packages.refresh --confirm") || strings.Contains(out, "Cache-only") {
		t.Errorf("code %d, stderr %q, output:\n%s", code, errOut, out)
	}
	if _, out, _ := run(t, "host", "updates", "--output", "table"); !strings.Contains(out, "unknown") || strings.Contains(out, "none") {
		t.Errorf("output:\n%s", out)
	}
}
