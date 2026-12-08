package hostservice

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

type rebootRig struct {
	state RebootState
	boot  string
	sent  []notifier.Event
	w     *rebootWatch
}

func newRebootRig(t *testing.T, dir string) *rebootRig {
	t.Helper()
	r := &rebootRig{boot: "boot-one"}
	r.w = r.watch(dir)
	return r
}

// watch is a fresh watch on the same host and state, as after a restart of the service.
func (r *rebootRig) watch(dir string) *rebootWatch {
	return &rebootWatch{check: func() (RebootState, error) { return r.state, nil }, bootID: func() string { return r.boot },
		state: dir, log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		submit: func(ev notifier.Event) bool { r.sent = append(r.sent, ev); return true }}
}

func TestRebootWatchReportsOncePerBoot(t *testing.T) {
	state := t.TempDir()
	r := newRebootRig(t, state)
	ctx := context.Background()

	r.w.look(ctx)
	if len(r.sent) != 0 {
		t.Fatalf("reported without a needed restart: %v", r.sent)
	}
	r.state = RebootState{Required: true, Reason: "file", Packages: []string{"libc6", "linux-image-6.1"}}
	r.w.look(ctx)
	r.w.look(ctx)
	// Another package asking for the same restart is no new cause.
	r.state.Packages = []string{"libc6", "openssl"}
	r.w.look(ctx)
	// Neither is a restart of the host service.
	r.watch(state).look(ctx)
	if len(r.sent) != 1 || r.sent[0].Type != notifier.EventRebootRequired || !slices.Equal(r.sent[0].Packages, []string{"libc6", "linux-image-6.1"}) {
		t.Fatalf("sent = %+v", r.sent)
	}

	// After the restart of the host the marker is gone, and a new one is a new cause.
	r.boot, r.state = "boot-two", RebootState{}
	r.w.look(ctx)
	r.state = RebootState{Required: true, Reason: "file"}
	r.w.look(ctx)
	r.watch(state).look(ctx)
	if len(r.sent) != 2 {
		t.Fatalf("sent = %d", len(r.sent))
	}
}

func TestRebootWatchNamesTheKernel(t *testing.T) {
	r := newRebootRig(t, t.TempDir())
	r.state = RebootState{Required: true, Reason: "kernel"}
	r.w.look(context.Background())
	if len(r.sent) != 1 || r.sent[0].Cause != notifier.CauseKernel {
		t.Fatalf("sent = %+v", r.sent)
	}
}

func TestRebootRecordWithUnknownFormatNumberIsKeptAndTheRestartStillReported(t *testing.T) {
	cases := map[string]string{
		"higher":  `{"schema":2,"boot":"boot-one","added_later":true}`,
		"missing": `{"boot":"boot-one"}`,
		"plain":   "boot-one\n",
	}
	for name, doc := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, rebootSeenFile)
			if err := os.WriteFile(path, []byte(doc), 0o600); err != nil {
				t.Fatal(err)
			}
			r := newRebootRig(t, dir)
			r.state = RebootState{Required: true, Reason: "file"}
			r.w.look(context.Background())
			r.w.look(context.Background())
			if len(r.sent) != 1 {
				t.Fatalf("sent = %d", len(r.sent))
			}
			if got, _ := os.ReadFile(path); string(got) != doc {
				t.Fatalf("the record changed: %q", got)
			}
		})
	}
}
