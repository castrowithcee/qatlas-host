package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/tui"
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

// followSwitchHosts has a host service and the instance of alice that note their calls in one list, so a test sees
// the order of the two steps. failSet and failAllow make the step answer an error.
type followSwitchHosts struct {
	mu                 sync.Mutex
	order              []string
	failSet, failAllow bool
}

func (h *followSwitchHosts) note(s string) {
	h.mu.Lock()
	h.order = append(h.order, s)
	h.mu.Unlock()
}

func (h *followSwitchHosts) history() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return strings.Join(h.order, ",")
}

func startFollowSwitch(t *testing.T) *followSwitchHosts {
	t.Helper()
	h := &followSwitchHosts{}
	d := useFolderHost(t)
	eps := engineHost(t, d, "alice")
	startFakeHostService(t, fakeHandlers{control.NotifyFollowAllowCommand: func(raw json.RawMessage) any {
		var a control.NotifyFollowAllowArgs
		_ = json.Unmarshal(raw, &a)
		h.note(fmt.Sprintf("allow:%s:%v", a.User, *a.Allowed))
		if h.failAllow {
			return control.NewError(control.CodeInternal, "the list cannot be stored")
		}
		return control.NotifyFollowAllowedResult{}
	}})
	serveFake(t, eps["alice"], fakeHandlers{control.NotifyFollowSetCommand: func(raw json.RawMessage) any {
		var a control.NotifyFollowArgs
		_ = json.Unmarshal(raw, &a)
		h.note(fmt.Sprintf("set:%v", *a.FollowHost))
		if h.failSet {
			return control.NewError(control.CodeInternal, "the setting cannot be stored")
		}
		return control.NotifyFollowInfo{FollowHost: *a.FollowHost}
	}})
	return h
}

func TestNotifyFollowOfARootlessInstanceListsItAtTheHostFirstAndUnlistsItLast(t *testing.T) {
	h := startFollowSwitch(t)
	if code, _, stderr := run(t, "notify", "follow", "on", "--engine", "rootless:alice"); code != 0 {
		t.Fatalf("on: code %d, stderr %q", code, stderr)
	}
	if code, _, stderr := run(t, "notify", "follow", "off", "--engine", "rootless:alice"); code != 0 {
		t.Fatalf("off: code %d, stderr %q", code, stderr)
	}
	if got, want := h.history(), "allow:alice:true,set:true,set:false,allow:alice:false"; got != want {
		t.Fatalf("calls = %s, want %s", got, want)
	}
}

func TestNotifyFollowOfARootlessInstanceNamesTheHalfSwitchAndTheCommandToRepeat(t *testing.T) {
	h := startFollowSwitch(t)
	h.failSet = true
	code, _, stderr := run(t, "notify", "follow", "on", "--engine", "rootless:alice")
	if code == 0 || !strings.Contains(stderr, "lists this instance") || !strings.Contains(stderr, "sudo qhost notify follow on --engine rootless:alice") {
		t.Fatalf("on: code %d, stderr %q", code, stderr)
	}
	h.failSet, h.failAllow = false, true
	code, _, stderr = run(t, "notify", "follow", "off", "--engine", "rootless:alice")
	if code == 0 || !strings.Contains(stderr, "still lists it") || !strings.Contains(stderr, "sudo qhost notify follow off --engine rootless:alice") {
		t.Fatalf("off: code %d, stderr %q", code, stderr)
	}
	// A failing first step leaves nothing half done and is no half switch.
	h.failAllow = true
	h.order = nil
	code, _, stderr = run(t, "notify", "follow", "on", "--engine", "rootless:alice")
	if code == 0 || strings.Contains(stderr, "still lists") || h.history() != "allow:alice:true" {
		t.Fatalf("code %d, stderr %q, calls %s", code, stderr, h.history())
	}
}

func TestNotifyFollowOfTheSystemInstanceNeedsNoEntryAtTheHost(t *testing.T) {
	hostCalls := startFakeHostService(t, fakeHandlers{control.NotifyFollowAllowCommand: func(json.RawMessage) any { return control.NotifyFollowAllowedResult{} }})
	f := &followFake{root: true}
	startFakeService(t, f.handlers())
	if code, _, stderr := run(t, "notify", "follow", "on", "--engine", "system"); code != 0 || !f.follow {
		t.Fatalf("code %d, stderr %q, follow %v", code, stderr, f.follow)
	}
	if hostCalls.count(control.NotifyFollowAllowCommand) != 0 {
		t.Fatal("the system instance was listed at the host")
	}
}

func TestTheInterfaceSwitchesARootlessInstanceInTheSameOrder(t *testing.T) {
	h := startFollowSwitch(t)
	ctx := tui.WithEngine(context.Background(), "rootless:alice")
	b := newEngineBackend()
	if _, err := b.NotifyFollowSet(ctx, true); err != nil {
		t.Fatal(err)
	}
	if _, err := b.NotifyFollowSet(ctx, false); err != nil {
		t.Fatal(err)
	}
	if got, want := h.history(), "allow:alice:true,set:true,set:false,allow:alice:false"; got != want {
		t.Fatalf("calls = %s, want %s", got, want)
	}
}
