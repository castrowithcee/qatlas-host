package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
)

func existingInput(t *testing.T, key string, access backuptarget.Access) []byte {
	t.Helper()
	in, err := json.Marshal(backuptarget.Input{Key: key, Access: access})
	if err != nil {
		t.Fatal(err)
	}
	return in
}

func TestBackupAttachOpensTheRepositoryWithTheKeyAndCreatesNone(t *testing.T) {
	f := newBackupFixture(t)
	password, key := invented(t), invented(t)
	res, err := f.runner.Apply(context.Background(), ActionBackupAttachTarget, sftpArgs, existingInput(t, key, backuptarget.Access{Password: password}))
	if err != nil || res.Entry.Result != ResultApplied || res.Entry.Check != CheckPassed || !res.Entry.Reversible {
		t.Fatalf("%+v %v", res, err)
	}
	calls := strings.Join(f.w.calls, "\n")
	open := shellLine(backuptarget.UnitArgv("box", mustTarget(t, sftpArgs), "adopt", backuptarget.Repo.Open))
	if !strings.Contains(calls, open) || strings.Contains(calls, " init") || strings.Contains(calls, "systemctl") {
		t.Errorf("calls:\n%s", calls)
	}
	f.noSecretAnywhere(t, key, password)
	st, err := backuptarget.Read(backupTargetsPath)
	if err != nil || st.Targets["box"] != mustTarget(t, sftpArgs) {
		t.Fatalf("%+v %v", st, err)
	}
	if undo, err := f.runner.Undo(context.Background(), res.Entry.ID); err != nil || undo.Entry.Result != ResultApplied {
		t.Fatalf("undo %+v %v", undo, err)
	}
}

func TestBackupAttachWithAWrongKeyLeavesNothing(t *testing.T) {
	f := newBackupFixture(t)
	f.w.failRestic = true
	key := invented(t)
	res, err := f.runner.Apply(context.Background(), ActionBackupAttachTarget, sftpArgs, existingInput(t, key, backuptarget.Access{Password: invented(t)}))
	if err != nil || res.Entry.Result != ResultRestored {
		t.Fatalf("%+v %v", res, err)
	}
	if entries, _ := os.ReadDir(f.w.credDir); len(entries) != 0 {
		t.Errorf("credentials left: %v", entries)
	}
	if st, err := backuptarget.Read(backupTargetsPath); err != nil || len(st.Targets) != 0 {
		t.Errorf("list %+v %v", st, err)
	}
	f.noSecretAnywhere(t, key)
	f.w.calls = nil
	var arg *ArgumentError
	if _, err := f.runner.Apply(context.Background(), ActionBackupAttachTarget, sftpArgs, existingInput(t, "short", backuptarget.Access{Password: invented(t)})); !errors.As(err, &arg) || len(f.w.calls) != 0 {
		t.Errorf("a short key: %v, calls %v", err, f.w.calls)
	}
}

func TestBackupListSnapshotsReadsTheRepositoryWithoutALock(t *testing.T) {
	f := newBackupFixture(t)
	_, in := backupInput(t, "", backuptarget.Access{})
	if _, err := f.runner.Apply(context.Background(), ActionBackupAddTarget, []string{"disk", "local", "path=/srv/backup"}, in); err != nil {
		t.Fatal(err)
	}
	plan, err := f.runner.Registry.Describe(ActionBackupListSnapshots, []string{"disk"}, nil)
	if err != nil || !plan.Live || plan.NotReversible == "" || len(plan.Commands) != 1 ||
		!strings.HasSuffix(plan.Commands[0].Display(), " --no-lock snapshots --json --tag qhost") {
		t.Fatalf("%+v %v", plan, err)
	}
	if _, err := f.runner.Registry.Describe(ActionBackupListSnapshots, []string{"other"}, nil); err == nil {
		t.Error("the snapshots of an unknown target were planned")
	}
}
