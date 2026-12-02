package cli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// openSecretsInspect is a local repository with the stack folder demo whose secrets.env has the given mode.
func openSecretsInspect(t *testing.T, tree permTree, mode os.FileMode) control.SourceInspectResult {
	t.Helper()
	secrets := filepath.Join(tree.dir, "demo", "secrets.env")
	if err := os.Chmod(secrets, mode); err != nil {
		t.Fatal(err)
	}
	res := localInspect(false)
	res.Path = tree.dir
	res.Stacks = []control.SourceStack{{Name: "demo", Folder: "demo"}}
	return res
}

func TestPlanAccessTakesTheOthersFromAnOpenSecretsEnvInBothEngines(t *testing.T) {
	for _, tc := range []struct {
		name     string
		ctx      context.Context
		from, to os.FileMode
		group    bool
	}{
		{"system 0775", context.Background(), 0o775, 0o770, false},
		{"system 0644", context.Background(), 0o644, 0o640, false},
		{"rootless 0775", rootlessCtx(), 0o775, 0o770, true},
		{"rootless 0644", rootlessCtx(), 0o644, 0o640, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := useEnvGroup(t)
			tree := newPermTree(t)
			res := openSecretsInspect(t, tree, tc.from)
			plan, err := planAccess(tc.ctx, res)
			if err != nil || plan == nil || plan.changed() != 1 {
				t.Fatalf("plan %+v, err %v", plan, err)
			}
			text := strings.Join(plan.summary(), "\n")
			for _, want := range []string{"demo/secrets.env", fmt.Sprintf("mode %04o -> %04o", tc.from, tc.to), "lose the permissions of others"} {
				if !strings.Contains(text, want) {
					t.Errorf("summary lacks %q:\n%s", want, text)
				}
			}
			if strings.Contains(text, "group read") != tc.group {
				t.Errorf("group read in summary = %v, want %v:\n%s", !tc.group, tc.group, text)
			}
			if err := d.applyPermissionsForTest(t, plan); err != nil {
				t.Fatal(err)
			}
			secrets := filepath.Join(tree.dir, "demo", "secrets.env")
			if got := modeOf(t, secrets).Perm(); got != tc.to {
				t.Errorf("mode %04o, want %04o", got, tc.to)
			}
			if tc.group != (len(d.lchowns) == 1 && d.lchowns[0] == lchownCall{secrets, -1, envGroup}) {
				t.Errorf("group changes %+v, want group change = %v", d.lchowns, tc.group)
			}
		})
	}
}

func TestPlanAccessLeavesASecretsEnvWithoutOthersAlone(t *testing.T) {
	useEnvGroup(t)
	tree := newPermTree(t)
	for _, mode := range []os.FileMode{0o600, 0o640, 0o660} {
		if plan, err := planAccess(rootlessCtx(), openSecretsInspect(t, tree, mode)); err != nil || plan != nil {
			t.Fatalf("mode %04o: plan %+v, err %v", mode, plan, err)
		}
	}
}

func TestSourceMoveShowsAndSetsTheRightsOfAnOpenSecretsEnv(t *testing.T) {
	for _, system := range []bool{false, true} {
		t.Run(fmt.Sprint("system=", system), func(t *testing.T) {
			f := startMove(t, func(f *moveFake) {
				if err := os.WriteFile(filepath.Join(f.path, "secrets.env"), []byte("K=v\n"), 0o600); err != nil {
					t.Fatal(err)
				}
				if err := os.Chmod(filepath.Join(f.path, "secrets.env"), 0o775); err != nil {
					t.Fatal(err)
				}
			}, system)
			code, stdout, _ := run(t, "source", "move", f.path, "--into", f.into, "--output", "json")
			wantGroup := "true"
			if system {
				wantGroup = "false"
			}
			if code != 0 || !strings.Contains(stdout, `"secrets_env":{"path":"`+filepath.Join(f.path, "secrets.env")+`","from":"0775","to":"0770","group_read":`+wantGroup+`}`) {
				t.Fatalf("system %v: code %d, stdout %s", system, code, stdout)
			}
			if code, stdout, _ = run(t, "source", "move", f.path, "--into", f.into); code != 0 || !strings.Contains(stdout, "SECRETS_ENV") || !strings.Contains(stdout, "0775 -> 0770") {
				t.Fatalf("system %v: text preview: code %d, stdout %s", system, code, stdout)
			}
			if got := modeOf(t, filepath.Join(f.path, "secrets.env")).Perm(); got != 0o775 {
				t.Fatalf("the preview changed the mode to %04o", got)
			}
			f.move(t, 0)
			if got := modeOf(t, filepath.Join(f.target, "secrets.env")).Perm(); got != 0o770 {
				t.Errorf("system %v: mode after the move %04o, want 0770", system, got)
			}
		})
	}
}

func TestSourceMovePreviewNamesNothingForASecretsEnvWithoutOthers(t *testing.T) {
	f := startMove(t, func(f *moveFake) {
		if err := os.WriteFile(filepath.Join(f.path, "secrets.env"), []byte("K=v\n"), 0o640); err != nil {
			t.Fatal(err)
		}
	})
	if _, stdout, _ := run(t, "source", "move", f.path, "--into", f.into, "--output", "json"); strings.Contains(stdout, "secrets_env") {
		t.Fatalf("stdout %s", stdout)
	}
}

func TestSourceMoveTakenBackRestoresTheModeOfASecretsEnv(t *testing.T) {
	for _, system := range []bool{false, true} {
		t.Run(fmt.Sprint("system=", system), func(t *testing.T) {
			f := startMove(t, func(f *moveFake) {
				f.commitErr = control.NewError(control.CodePushRejected, "the remote branch moved; nothing was committed")
				if err := os.WriteFile(filepath.Join(f.path, "secrets.env"), []byte("K=v\n"), 0o600); err != nil {
					t.Fatal(err)
				}
				if err := os.Chmod(filepath.Join(f.path, "secrets.env"), 0o775); err != nil {
					t.Fatal(err)
				}
			}, system)
			out := f.move(t, 1)
			if out.Result != moveRolledBack {
				t.Fatalf("output = %+v", out)
			}
			if got := modeOf(t, filepath.Join(f.path, "secrets.env")).Perm(); got != 0o775 {
				t.Errorf("system %v: mode after the way back %04o, want 0775", system, got)
			}
		})
	}
}
