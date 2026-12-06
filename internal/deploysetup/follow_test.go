package deploysetup

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

func follows(t *testing.T, root string) bool {
	t.Helper()
	f, err := notifier.OpenFollow(filepath.Join(root, filepath.FromSlash(stateDir)))
	if err != nil {
		t.Fatal(err)
	}
	on, err := f.FollowsHost()
	if err != nil {
		t.Fatal(err)
	}
	return on
}

func TestAFreshSetupFollowsTheChannelsOfTheHost(t *testing.T) {
	f := newFakeHost(t, baseGroups, basePasswd)
	if _, err := f.setUp(); err != nil {
		t.Fatal(err)
	}
	if !follows(t, f.root) {
		t.Fatal("a fresh deploy service does not follow the host")
	}
	if info, err := os.Stat(filepath.Join(f.root, filepath.FromSlash(stateDir))); err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("state folder: %v, %v", info, err)
	}
}

// A deploy service with state, set up by an earlier release, keeps its own channels: nothing changes without the
// transition of the update.
func TestASetupOverExistingStateKeepsTheOwnChannels(t *testing.T) {
	f := newFakeHost(t, baseGroups, basePasswd)
	f.put(stateDir+"/notify.json", `{"schema":5,"channels":[]}`)
	if _, err := f.setUp(); err != nil {
		t.Fatal(err)
	}
	if follows(t, f.root) {
		t.Fatal("a setup over existing state switched to the channels of the host")
	}
}
