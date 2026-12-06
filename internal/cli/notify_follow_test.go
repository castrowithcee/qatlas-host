package cli

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// followFake keeps the follow setting of one instance and answers like a deploy service, with root as the only
// caller that may switch it.
type followFake struct {
	mu     sync.Mutex
	follow bool
	root   bool
}

func (f *followFake) handlers() fakeHandlers {
	return fakeHandlers{
		control.NotifyFollowShowCommand: func(json.RawMessage) any {
			f.mu.Lock()
			defer f.mu.Unlock()
			return control.NotifyFollowInfo{FollowHost: f.follow}
		},
		control.NotifyFollowSetCommand: func(raw json.RawMessage) any {
			var a control.NotifyFollowArgs
			_ = json.Unmarshal(raw, &a)
			f.mu.Lock()
			defer f.mu.Unlock()
			if !f.root {
				return control.NewError(control.CodeNotRoot, "only root may switch")
			}
			f.follow = *a.FollowHost
			return control.NotifyFollowInfo{FollowHost: f.follow}
		},
		control.NotifyListCommand: func(json.RawMessage) any {
			return control.NotifyListResult{Channels: []control.NotifyChannelInfo{{Name: "ops-chat", Type: control.NotifySlack}}}
		},
	}
}

func TestNotifyFollowShowsAndSwitches(t *testing.T) {
	f := &followFake{root: true}
	startFakeService(t, f.handlers())
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"notify", "follow"}, "false"},
		{[]string{"notify", "follow", "on"}, "true"},
		{[]string{"notify", "follow", "--engine", "system"}, "true"},
		{[]string{"notify", "follow", "off", "--engine", "system"}, "false"},
	} {
		code, stdout, stderr := run(t, c.args...)
		if code != 0 || !strings.Contains(strings.ToLower(stdout), c.want) {
			t.Fatalf("%v: code %d, stdout %q, stderr %q", c.args, code, stdout, stderr)
		}
	}
	if f.follow {
		t.Fatal("the last off did not reach the service")
	}
}

func TestNotifyFollowWithoutSudoIsRefused(t *testing.T) {
	f := &followFake{}
	startFakeService(t, f.handlers())
	code, stdout, stderr := run(t, "notify", "follow", "on")
	if code == 0 || !strings.Contains(stderr, "sudo") || f.follow {
		t.Fatalf("code %d, stdout %q, stderr %q, follow %v", code, stdout, stderr, f.follow)
	}
	// Showing needs no switch.
	if code, stdout, stderr = run(t, "notify", "follow"); code != 0 {
		t.Fatalf("show: code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

func TestNotifyFollowRejectsOtherWords(t *testing.T) {
	startFakeService(t, (&followFake{root: true}).handlers())
	for _, args := range [][]string{{"notify", "follow", "maybe"}, {"notify", "follow", "on", "off"}} {
		if code, _, stderr := run(t, args...); code == 0 || !strings.Contains(stderr, "on, off or nothing") {
			t.Errorf("%v: code %d, stderr %q", args, code, stderr)
		}
	}
}

func TestNotifyListOfAFollowingInstanceSaysItsChannelsRest(t *testing.T) {
	f := &followFake{root: true, follow: true}
	startFakeService(t, f.handlers())
	code, stdout, stderr := run(t, "notify", "list", "--engine", "system")
	if code != 0 || !strings.Contains(stdout, "ops-chat") || !strings.Contains(stderr, "follows the channels of the host") {
		t.Fatalf("code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	f.follow = false
	if _, _, stderr = run(t, "notify", "list", "--engine", "system"); stderr != "" {
		t.Fatalf("an own-channel instance printed a note: %q", stderr)
	}
}
