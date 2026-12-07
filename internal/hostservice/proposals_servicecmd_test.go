package hostservice

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/usagehistory"
)

func submitKind(e env, kind, content string) error {
	return e.do(control.ProposalSubmitCommand, control.ProposalSubmitArgs{Kind: kind, Content: json.RawMessage(content)}, nil)
}

func TestHostStorageCleanProposalTakesNoMember(t *testing.T) {
	var peer atomic.Uint32
	peer.Store(4100) // an administrator without root
	e := startNotify(t, &peer, &fakeSender{})
	var info control.ProposalInfo
	if err := e.do(control.ProposalSubmitCommand,
		control.ProposalSubmitArgs{Kind: control.ProposalKindHostStorageClean, Content: json.RawMessage(`{}`)}, &info); err != nil || info.ID == "" {
		t.Fatalf("info = %+v, %v", info, err)
	}
	for name, content := range map[string]string{"member": `{"all":true}`, "null": `null`, "array": `[]`} {
		t.Run(name, func(t *testing.T) {
			wantCode(t, submitKind(e, control.ProposalKindHostStorageClean, content), control.CodeInvalid)
		})
	}
	// The kind of a deploy service is not kept here.
	wantCode(t, submitKind(e, control.ProposalKindStorageClean, `{}`), control.CodeInvalid)
}

func TestHookRefreshProposalIsRefusedWhileTheReceiverIsNotSetUp(t *testing.T) {
	for name, tc := range map[string]struct {
		setUp bool
		code  string
	}{"set up": {true, ""}, "not set up": {false, control.CodeInvalid}} {
		t.Run(name, func(t *testing.T) {
			var peer atomic.Uint32
			peer.Store(4100)
			e := startWith(t, func(net.Conn) (uint32, error) { return peer.Load(), nil }, func(c *Config) {
				c.HookSetUp = func() bool { return tc.setUp }
			})
			err := submitKind(e, control.ProposalKindHookRefresh, `{}`)
			if tc.code == "" && err != nil {
				t.Fatal(err)
			}
			if tc.code != "" {
				wantCode(t, err, tc.code)
			}
			wantCode(t, submitKind(e, control.ProposalKindHookRefresh, `{"unit":"x"}`), control.CodeInvalid)
		})
	}
}

// The cleanup of the host service takes only what is older than the retention of its store: day files of the
// action log inside its retention stay, and so do the newest rows of the usage history. Expired data going is
// covered by TestStorageCleanupDeletesOnlyExpiredAndShrinksTheDatabase.
func TestStorageCleanupLeavesWhatIsInsideTheRetention(t *testing.T) {
	r := newStorageRig(t, usagehistory.Config{Enabled: true, Raw: time.Minute, Minutes: time.Hour, Hours: 48 * time.Hour})
	r.s.now = func() time.Time { return time.Date(2030, 4, 2, 12, 0, 0, 0, time.UTC) }
	r.s.storageFree = func(string) (uint64, error) { return 1 << 40, nil }
	r.writeFile(t, "logs/2030-01-03.jsonl", "{}\n") // inside the retention
	r.writeFile(t, "logs/2030-04-01.jsonl", "{}\n")
	before, _ := r.st.overview(nil)
	if _, err := r.st.cleanup(nil); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"2030-01-03.jsonl", "2030-04-01.jsonl"} {
		if _, err := os.Stat(filepath.Join(r.dir, "logs", file)); err != nil {
			t.Errorf("%s was removed: %v", file, err)
		}
	}
	after, _ := r.st.overview(nil)
	for _, key := range []string{"metrics.db"} {
		if sizeOf(after, key) <= 0 {
			t.Errorf("%s was emptied: before %d, after %d", key, sizeOf(before, key), sizeOf(after, key))
		}
	}
}
