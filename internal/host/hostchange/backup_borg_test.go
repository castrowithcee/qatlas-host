package hostchange

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/backuprun"
	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
)

func TestBackupAddWithBorgCreatesItsRepositoryAndKeepsTheSecretsOut(t *testing.T) {
	f := newBackupFixture(t)
	password := invented(t)
	key, in := backupInput(t, "", backuptarget.Access{Password: password})
	args := append(append([]string{}, sftpArgs...), "tool=borg")
	res, err := f.runner.Apply(context.Background(), ActionBackupAddTarget, args, in)
	if err != nil || res.Entry.Result != ResultApplied || res.Entry.Check != CheckPassed {
		t.Fatalf("%+v %v", res, err)
	}
	init := shellLine(backuptarget.UnitArgv("box", mustTarget(t, args), "init", backuptarget.Repo.Init))
	set := "[builtin] backup-target set box sftp auth=password host=backup.example.org path=backups port=23 tool=borg user=u100"
	if calls := strings.Join(f.w.calls, "\n"); !strings.Contains(calls, init) || !strings.Contains(calls, set) || !strings.HasSuffix(init, " init --encryption=repokey --make-parent-dirs") {
		t.Errorf("calls:\n%s", calls)
	}
	if !strings.Contains(res.Entry.Sentence, "create the borg repository at the target with borg init") {
		t.Errorf("sentence %q", res.Entry.Sentence)
	}
	f.noSecretAnywhere(t, key, password)

	plan, err := f.runner.Registry.Describe(ActionBackupCheckTarget, []string{"box"}, nil)
	if err != nil || len(plan.Commands) != 2 || !strings.Contains(plan.Commands[1].Display(), " borg --bypass-lock --rsh ") {
		t.Fatalf("check %+v %v", plan.Commands, err)
	}
}

func TestBackupAddRefusesBorgWhereItCannotReachTheRepository(t *testing.T) {
	f := newBackupFixture(t)
	_, in := backupInput(t, "", backuptarget.Access{KeyID: invented(t), SecretKey: invented(t)})
	_, err := f.runner.Apply(context.Background(), ActionBackupAddTarget,
		[]string{"cloud", "s3", "endpoint=https://s3.example.com", "bucket=demo-backups", "tool=borg"}, in)
	if err == nil || !strings.Contains(err.Error(), "needs restic") || len(f.w.calls) != 0 {
		t.Fatalf("%v, calls %v", err, f.w.calls)
	}
}

func TestBackupEnableWithABorgTargetWritesUnitsThatRunBorg(t *testing.T) {
	f := newRegularFixture(t)
	box := backuptarget.Target{Kind: backuptarget.KindLocal, Path: "/srv/borg", Tool: backuptarget.ToolBorg}
	data, _ := backuptarget.NewState().With("box", &box).Marshal()
	if err := os.WriteFile(backupTargetsPath, data, 0o640); err != nil {
		t.Fatal(err)
	}
	f.apply(t, ActionBackupEnable, BackupEnableArgs("box", []string{"mon"}, 90, "UTC")...)
	service, check := f.read(t, backuprun.ServicePath), f.read(t, backuprun.CheckServicePath)
	if !strings.Contains(service, " borg create --json ") || !strings.Contains(service, "Environment=BORG_REPO=/srv/borg\n") ||
		strings.Contains(service, "restic") {
		t.Errorf("service:\n%s", service)
	}
	if !strings.Contains(check, " borg --bypass-lock check\n") || strings.Contains(check, "restic") {
		t.Errorf("check:\n%s", check)
	}
}
