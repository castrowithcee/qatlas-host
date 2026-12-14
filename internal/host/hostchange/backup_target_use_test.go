package hostchange

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/backuprun"
	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/host/hostservices"
)

// useServices makes the removal of a target read the invented units in active: unit name to ActiveState; any other
// unit is not loaded.
func (f *backupFixture) useServices(active map[string]string) BackupHost {
	h := BackupHost{Root: f.dir, Services: hostservices.Reader{Exec: func(_ context.Context, argv []string) ([]byte, []byte, error) {
		state, ok := active[argv[len(argv)-1]]
		if !ok {
			return []byte("LoadState=not-found\nActiveState=inactive\n"), nil, nil
		}
		return []byte("LoadState=loaded\nActiveState=" + state + "\nSubState=x\n"), nil, nil
	}}}
	r := NewRegistry()
	if err := RegisterBackupRunActions(r, h); err != nil {
		panic(err)
	}
	f.runner.Registry.defs[ActionBackupRemoveTarget] = r.defs[ActionBackupRemoveTarget]
	return h
}

func (f *backupFixture) addDisk(t *testing.T) {
	t.Helper()
	_, in := backupInput(t, "", backuptarget.Access{})
	if res, err := f.runner.Apply(context.Background(), ActionBackupAddTarget, []string{"disk", "local", "path=/srv/backup"}, in); err != nil || res.Entry.Result != ResultApplied {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestBackupRemoveRefusesATargetInUse(t *testing.T) {
	const timer = "regular backup uses"
	for name, tc := range map[string]struct {
		target string
		timer  bool
		active map[string]string
		want   string
	}{
		"timer on the target":     {target: "disk", timer: true, want: timer},
		"timer on another target": {target: "other", timer: true},
		"timer off":               {target: "disk"},
		"run active":              {target: "disk", active: map[string]string{backuprun.ServiceUnit: "activating"}, want: backuprun.ServiceUnit},
		"check active":            {target: "disk", active: map[string]string{backuprun.CheckServiceUnit: "active"}, want: backuprun.CheckServiceUnit},
		"transient unit active":   {target: "disk", active: map[string]string{"qhost-backup-disk-restore.service": "active"}, want: "qhost-backup-disk-restore.service"},
		"run of another target":   {target: "other", active: map[string]string{backuprun.ServiceUnit: "active"}},
		"unit of another target":  {target: "disk", active: map[string]string{"qhost-backup-other-check.service": "active"}},
		"ended unit":              {target: "disk", active: map[string]string{"qhost-backup-disk-check.service": "inactive"}},
	} {
		t.Run(name, func(t *testing.T) {
			f := newBackupFixture(t)
			f.addDisk(t)
			h := f.useServices(tc.active)
			f.useRegularBackup(t, h, tc.target, tc.timer)
			res, err := f.runner.Apply(context.Background(), ActionBackupRemoveTarget, []string{"disk"}, nil)
			if tc.want == "" {
				if err != nil || res.Entry.Result != ResultApplied {
					t.Fatalf("%+v %v", res, err)
				}
				return
			}
			var refused *RefusedError
			if !errors.As(err, &refused) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want a refusal naming %q, got %v", tc.want, err)
			}
			if st, _ := readBackupTargets(); len(st.Targets) != 1 {
				t.Error("the refused removal changed the list")
			}
		})
	}
}

// useRegularBackup writes the settings of the regular backup naming target and, with timer, its timer.
func (f *backupFixture) useRegularBackup(t *testing.T, h BackupHost, target string, timer bool) {
	t.Helper()
	s := backuprun.NewSettings()
	s.Target = target
	data, err := s.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{backuprun.SettingsPath: data}
	if timer {
		files[backuprun.TimerPath] = nil
	}
	for p, content := range files {
		if err := os.MkdirAll(filepath.Dir(h.path(p)), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(h.path(p), content, 0o640); err != nil {
			t.Fatal(err)
		}
	}
}
