package backup

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/compose"
)

func names(items []Item) []string {
	var out []string
	for _, it := range items {
		out = append(out, it.Kind+" "+it.Name)
	}
	return out
}

func TestBackupOfARunLeavesOutAVolumeThatDoesNotExistYet(t *testing.T) {
	const command = "  command: [pg-dump-fake, --all]\n"
	for name, tc := range map[string]struct {
		rules    string
		saved    []string
		restored int
	}{
		"beside other data": {"version: 1\nbackup:\n  paths: [data/db]\n  volumes: [pgdata, fresh]\n", []string{"path data/db", "volume pgdata"}, 2},
		"the only volume":   {"version: 1\nbackup:\n  volumes: [fresh]\n", nil, 0},
		"beside a command":  {"version: 1\nbackup:\n  volumes: [fresh]\n" + command, []string{"command "}, 0},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t, tc.rules)
			e.docker.running = false
			e.docker.volumes["fresh"] = "demo_fresh"
			e.docker.missing = map[string]bool{"demo_fresh": true}
			if _, err := e.create(); err == nil || !strings.Contains(err.Error(), "deploy the stack first") {
				t.Fatalf("a backup outside a run: %v", err)
			}
			id, err := e.m.ForRuns().Create(context.Background(), e.stack(), testCommit, e.log)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.ContainsFunc(e.log.lines, func(l string) bool { return strings.Contains(l, `volume "fresh" does not exist yet`) }) {
				t.Fatalf("the log does not name the volume: %q", e.log.lines)
			}
			list, err := e.m.List("demo")
			if err != nil || len(list) != 1 || !slices.Equal(names(list[0].Items), tc.saved) {
				t.Fatalf("backups %+v, %v", list, err)
			}
			// The failed run may have created the volume, or not.
			for _, missing := range []bool{true, false} {
				e.docker.missing["demo_fresh"], e.docker.calls = missing, nil
				if err := e.m.ForRuns().Restore(context.Background(), e.stack(), id, e.log); err != nil {
					t.Fatalf("rollback with the volume missing %v: %v", missing, err)
				}
				if n := len(destructive(e)); n != tc.restored {
					t.Fatalf("rollback changed %d targets: %q", n, destructive(e))
				}
			}
		})
	}
}

func TestBackupOfARunFailsWhenAVolumeCannotBeInspected(t *testing.T) {
	e := newEnv(t, rulesYAML)
	e.docker.running = false
	e.docker.fail = func(sum string) error {
		if strings.HasPrefix(sum, "docker volume inspect") {
			return &compose.ExitError{Code: 1}
		}
		return nil
	}
	if _, err := e.m.ForRuns().Create(context.Background(), e.stack(), testCommit, e.log); err == nil || !strings.Contains(err.Error(), "cannot be inspected") {
		t.Fatalf("err = %v", err)
	}
	if dirs := e.backupDirs(); len(dirs) != 0 {
		t.Fatalf("a failed backup left %v", dirs)
	}
}

func TestRestoreByHandRefusesABackupWithoutData(t *testing.T) {
	e := newEnv(t, "version: 1\nbackup:\n  volumes: [pgdata]\n")
	e.docker.missing = map[string]bool{"demo_pgdata": true}
	id, err := e.m.ForRuns().Create(context.Background(), e.stack(), testCommit, e.log)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.m.Restore(context.Background(), e.stack(), id, e.log); err == nil {
		t.Fatal("a backup without data was restored")
	}
}
