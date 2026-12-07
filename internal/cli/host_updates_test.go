package cli

import (
	"context"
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
