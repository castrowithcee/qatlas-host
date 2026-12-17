package cli

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
)

// sharedRepository is what restic prints for a repository of this host, web, and the host db.
const sharedRepository = `[{"time":"2030-01-01T03:00:00Z","hostname":"web","id":"0123456789abcdef","short_id":"01234567"},` +
	`{"time":"2030-01-02T03:00:00Z","hostname":"db","id":"89abcdef01234567","short_id":"89abcdef"}]`

func ownHostName(t *testing.T, name string) {
	t.Helper()
	old := hostName
	hostName = func() (string, error) { return name, nil }
	t.Cleanup(func() { hostName = old })
}

func TestBackupTargetAddExistingAsksForTheKeyAndListsTheSnapshots(t *testing.T) {
	ownHostName(t, "web")
	key := inventedSecret(t)
	f := newBackupCLIFixture(t, backuptarget.ConfirmPart, key)
	f.exec.snapshots = sharedRepository
	code, out, errOut := run(t, "backup", "target", "add", "old", "local", "path=/srv/backup", "--existing", "--confirm")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	in, err := backuptarget.ParseExistingInput(f.input)
	if err != nil || in.Key != key || in.Confirm != "" {
		t.Fatalf("input %+v %v", in, err)
	}
	if strings.Contains(out+errOut, key) || strings.Contains(out+errOut, f.key) {
		t.Fatalf("a key shows: stdout %q, stderr %q", out, errOut)
	}
	if calls := strings.Join(f.exec.calls, "\n"); calls != "demo-open old\ndemo-snapshots old" {
		t.Errorf("calls %q", calls)
	}
	for _, want := range []string{"89abcdef", "01234567", "warning: the repository also holds snapshots of db."} {
		if !strings.Contains(errOut, want) {
			t.Errorf("stderr lacks %q: %s", want, errOut)
		}
	}
}

func TestBackupTargetAddExistingStandsWhenTheSnapshotsCannotBeRead(t *testing.T) {
	ownHostName(t, "web")
	f := newBackupCLIFixture(t, backuptarget.ConfirmPart, inventedSecret(t))
	f.exec.snapshots = "connection lost"
	code, out, errOut := run(t, "backup", "target", "add", "old", "local", "path=/srv/backup", "--existing", "--confirm", "--output", "json")
	if code != 0 || decode(t, out)["result"] != "applied" || !strings.Contains(errOut, "the target is set up, but its snapshots could not be read") {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out, errOut)
	}
}

func TestBackupTargetSnapshotsReportsTheListAndTheOtherHosts(t *testing.T) {
	ownHostName(t, "web")
	f := newBackupCLIFixture(t, backuptarget.ConfirmPart, "")
	f.exec.snapshots = sharedRepository
	code, out, errOut := run(t, "backup", "target", "snapshots", "box", "--confirm", "--output", "json")
	m := decode(t, out)
	list, _ := m["snapshots"].([]any)
	others, _ := m["other_hosts"].([]any)
	if code != 0 || len(list) != 2 || list[0].(map[string]any)["host"] != "db" || len(others) != 1 || others[0] != "db" {
		t.Fatalf("code %d, report %v, stderr %q", code, m, errOut)
	}
	f.exec.snapshots = "no list"
	if code, _, errOut := run(t, "backup", "target", "snapshots", "box", "--confirm"); code == 0 || !strings.Contains(errOut, "cannot be read") {
		t.Errorf("code %d, stderr %q", code, errOut)
	}
	if code, _, errOut := run(t, "backup", "target", "snapshots", "box", "--confirm", "--agent"); code == 0 || !strings.Contains(errOut, "person") {
		t.Errorf("agent: code %d, stderr %q", code, errOut)
	}
}
