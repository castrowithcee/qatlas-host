package cli

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
	"github.com/castrowithcee/qatlas-host/internal/host/backuprun"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/netshow"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/host/usage"
	"github.com/castrowithcee/qatlas-host/internal/hostdescription"
	"github.com/castrowithcee/qatlas-host/internal/uninstall"
)

// useDescribeHost makes 'backup describe' read an empty host whose programs and sources all fail.
func useDescribeHost(t *testing.T, scratch string) (file string) {
	t.Helper()
	oldHost, oldPath, root := describeHost, describePath, t.TempDir()
	t.Cleanup(func() { describeHost, describePath = oldHost, oldPath })
	describePath = filepath.Join(t.TempDir(), "host.json")
	describeHost = func(s backuprun.Settings) hostdescription.Host {
		h := oldHost(s)
		h.Root, h.Metrics, h.Runtime, h.Scratch = root, root+"/none.db", root+"/none", scratch
		h.Usage = usage.Source{ProcRoot: root}
		h.Run = func(context.Context, string, ...string) ([]byte, error) {
			return nil, errors.New("invented failure text")
		}
		h.GPUs = func(context.Context) ([]usage.GPU, error) { return nil, errors.New("invented failure text") }
		h.Interfaces = func() ([]netshow.Interface, error) { return nil, errors.New("invented failure text") }
		return h
	}
	return describePath
}

func TestBackupDescribeEndsWellWhenNothingCanBeRead(t *testing.T) {
	useHostFixture(t, 0)
	useRegularBackupActions(t)
	file := useDescribeHost(t, t.TempDir())
	code, stdout, stderr := run(t, "backup", "describe", "--output", "json")
	if code != 0 || !strings.Contains(stdout, file) || !strings.Contains(stdout, `"system.hostname"`) {
		t.Fatalf("code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	data, err := os.ReadFile(file)
	var d hostdescription.Description
	if err != nil || json.Unmarshal(data, &d) != nil || d.Format != hostdescription.Format || len(d.Unavailable) < 10 {
		t.Fatalf("%v: %s", err, data)
	}
	if strings.Contains(string(data)+stdout+stderr, "invented failure text") {
		t.Errorf("the text of an error is shown: %s", data)
	}
}

func TestBackupDescribeNamesWhatCannotBeReadInEveryFormat(t *testing.T) {
	useHostFixture(t, 0)
	useRegularBackupActions(t)
	file := useDescribeHost(t, t.TempDir())
	for _, format := range []string{"table", "compact", "toon", "json"} {
		code, stdout, stderr := run(t, "backup", "describe", "--output", format)
		if code != 0 || stderr != "" || !strings.Contains(stdout, file) || !strings.Contains(stdout, "system.hostname") || !strings.Contains(stdout, "needs.host") {
			t.Errorf("%s: code %d, stdout %q, stderr %q", format, code, stdout, stderr)
		}
	}
}

func TestBackupDescribeNeedsRootAndARunningBackup(t *testing.T) {
	useRegularBackupActions(t)
	file := useDescribeHost(t, filepath.Join(t.TempDir(), "none"))
	useHostFixture(t, 1000)
	if code, _, stderr := run(t, "backup", "describe"); code == 0 || !strings.Contains(stderr, "root") {
		t.Errorf("without root: code %d, stderr %q", code, stderr)
	}
	useHostFixture(t, 0)
	if code, _, stderr := run(t, "backup", "describe"); code == 0 || !strings.Contains(stderr, "no regular backup is running") {
		t.Errorf("without a backup: code %d, stderr %q", code, stderr)
	}
	if _, err := os.Stat(file); err == nil {
		t.Error("a refused run wrote the description")
	}
}

// The host part cannot import the lists that name these paths.
func TestTheRegularBackupSavesTheKeyFilesOfTheStationsAndLeavesOutTheFilesOfQhost(t *testing.T) {
	for _, a := range control.StationAccounts() {
		if !slices.Contains(backuprun.DefaultInclude, a.KeysFile()) {
			t.Errorf("%s is not saved", a.KeysFile())
		}
	}
	alice, err := deploysetup.NewInstance("alice")
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, p := range uninstall.Targets(true, []string{"qhost.1", "qhost-backup-run.1"}, alice) {
		if !strings.HasPrefix(p, "/usr/local/") {
			continue
		}
		seen++
		if !slices.ContainsFunc(backuprun.FixedExclude, func(pattern string) bool { ok, _ := path.Match(pattern, p); return ok }) {
			t.Errorf("the file %s of qhost is saved", p)
		}
	}
	if seen < 10 {
		t.Errorf("only %d files of qhost lie in /usr/local", seen)
	}
}

func TestTheDescriptionTransitionLeavesAHostWithoutTheBackupAloneAndSeesAnOldService(t *testing.T) {
	old := backupCheckHost
	t.Cleanup(func() { backupCheckHost = old })
	backupCheckHost = func() hostchange.BackupHost { return hostchange.BackupHost{Env: pkgmgr.Env{}} }
	root := t.TempDir()
	if done, err := backupDescriptionTransition.done(context.Background(), root); !done || err != nil {
		t.Fatalf("done = %v, %v without the regular backup", done, err)
	}
	service := filepath.Join(root, backuprun.ServicePath)
	if err := os.MkdirAll(filepath.Dir(service), 0o755); err != nil {
		t.Fatal(err)
	}
	for content, want := range map[string]bool{"[Service]\nExecStart=/bin/true\n": false,
		"[Service]\nExecStartPre=-+" + strings.Join(backuprun.DescribeCommand, " ") + "\nExecStart=/bin/true\n": true} {
		if err := os.WriteFile(service, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		if done, err := backupDescriptionTransition.done(context.Background(), root); done != want || err != nil {
			t.Errorf("done = %v, %v, want %v for %q", done, err, want, content)
		}
	}
	if !slices.ContainsFunc(transitions, func(tr transition) bool { return tr.name == backupDescriptionName }) {
		t.Error("the update does not run the transition")
	}
}
