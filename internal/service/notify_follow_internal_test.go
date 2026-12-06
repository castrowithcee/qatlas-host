package service

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/eventdrop"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

func setFollow(t *testing.T, n *notifyService, follow bool) {
	t.Helper()
	raw, _ := json.Marshal(control.NotifyFollowArgs{FollowHost: &follow})
	if _, err := n.handleFollowSet(context.Background(), raw); err != nil {
		t.Fatal(err)
	}
}

// dropped returns the events in the drop folder in the order they were dropped.
func dropped(t *testing.T, dir string) []notifier.Event {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []notifier.Event
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		ev, err := eventdrop.Decode(e.Name(), data)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, ev)
	}
	return out
}

func TestAFollowingInstanceDropsItsEventsAndSendsNone(t *testing.T) {
	e := newNoticeEnv(t)
	e.eventDir = t.TempDir()
	n := e.start(t)
	e.add(t, n, "ops")
	setFollow(t, n, true)
	n.runEvent(engine.Event{Kind: engine.ResultFailed, Stack: "web", Run: "r1", Commit: "0123456789abcdef", Error: "check failed"})
	n.checkFailed("web", "registry down", 2)
	n.close()
	got := dropped(t, e.eventDir)
	if len(got) != 2 || got[0].Type != notifier.EventFailed || got[0].Stack != "web" || got[1].Type != notifier.EventCheckFailed {
		t.Fatalf("dropped = %+v", got)
	}
	if e.count() != 0 {
		t.Fatalf("a following instance sent %d messages itself", e.count())
	}
}

func TestAnInstanceWithOwnChannelsSendsAndDropsNothing(t *testing.T) {
	e := newNoticeEnv(t)
	e.eventDir = t.TempDir()
	n := e.start(t)
	e.add(t, n, "ops")
	setFollow(t, n, true)
	setFollow(t, n, false)
	n.runEvent(engine.Event{Kind: engine.ResultFailed, Stack: "web", Run: "r1", Commit: "0123456789abcdef", Error: "check failed"})
	e.await(t, 1)
	n.close()
	if got := dropped(t, e.eventDir); len(got) != 0 {
		t.Fatalf("dropped = %+v", got)
	}
}

// The record of update notices stays in the instance: a notice handed to the host is not handed over again, also
// after a restart.
func TestAFollowingInstanceHandsAnUpdateNoticeOverOncePerVersion(t *testing.T) {
	e := newNoticeEnv(t)
	e.eventDir = t.TempDir()
	first := e.start(t)
	setFollow(t, first, true)
	first.updateAvailable(notice("1.1.0"))
	first.updateAvailable(notice("1.1.0"))
	first.close()
	second := e.start(t)
	second.updateAvailable(notice("1.1.0"))
	second.updateAvailable(notice("1.2.0"))
	second.close()
	got := dropped(t, e.eventDir)
	if len(got) != 2 || got[0].Items[0].Available != "1.1.0" || got[1].Items[0].Available != "1.2.0" || e.count() != 0 {
		t.Fatalf("dropped = %+v, sent %d", got, e.count())
	}
}

// A drop folder that is missing loses nothing: the failure is in the service log without a credential, and the
// notice stays unrecorded, so the next opening hands it over.
func TestAFailedDropIsLoggedWithoutCredentialsAndTheNoticeStaysOpen(t *testing.T) {
	e := newNoticeEnv(t)
	e.eventDir = filepath.Join(t.TempDir(), "missing")
	n := e.start(t)
	e.add(t, n, "ops")
	setFollow(t, n, true)
	n.updateAvailable(notice("1.1.0"))
	if err := os.Mkdir(e.eventDir, 0o700); err != nil {
		t.Fatal(err)
	}
	n.updateAvailable(notice("1.1.0"))
	n.close()
	if got := dropped(t, e.eventDir); len(got) != 1 || e.count() != 0 {
		t.Fatalf("dropped = %+v, sent %d", got, e.count())
	}
	e.mu.Lock()
	out := e.logs.String()
	e.mu.Unlock()
	if !strings.Contains(out, "notification not handed to the host service") || strings.Contains(out, noticeToken) ||
		strings.Contains(out, "signing-key-not-real") {
		t.Fatalf("log = %s", out)
	}
}

// Only root switches the setting; an administrator without sudo and any other user are refused.
func TestOnlyRootSwitchesTheFollowSetting(t *testing.T) {
	group, passwd := writeDatabase(t, inventedGroups, inventedUsers)
	for _, tc := range []struct {
		uid  uint32
		code string
	}{{4100, control.CodeNotRoot}, {4102, control.CodeNoAccess}, {0, ""}} {
		state := filepath.Join(t.TempDir(), "state")
		ep := runService(t, Config{Version: "x", StateDir: state, EventDir: t.TempDir(), GroupFile: group, PasswdFile: passwd,
			PeerCheck: func(net.Conn) (uint32, error) { return tc.uid, nil }})
		cl, err := client.Dial(context.Background(), ep)
		if err != nil {
			t.Fatal(err)
		}
		follow := true
		var got control.NotifyFollowInfo
		err = cl.Call(context.Background(), control.NotifyFollowSetCommand, control.NotifyFollowArgs{FollowHost: &follow}, &got)
		_ = cl.Close()
		var ce *control.Error
		switch {
		case tc.code == "" && (err != nil || !got.FollowHost):
			t.Fatalf("root: %+v, %v", got, err)
		case tc.code != "" && (!errors.As(err, &ce) || ce.Code != tc.code):
			t.Fatalf("user %d: %v, want %s", tc.uid, err, tc.code)
		}
		f, err := notifier.OpenFollow(state)
		if err != nil {
			t.Fatal(err)
		}
		if on, err := f.FollowsHost(); err != nil || on != (tc.code == "") {
			t.Fatalf("user %d: stored %v, %v", tc.uid, on, err)
		}
	}
}

func TestTheFollowSettingIsOwnChannelsUntilSwitchedAndNeedsAValue(t *testing.T) {
	e := newNoticeEnv(t)
	n := e.start(t)
	defer n.close()
	res, err := n.handleFollowShow(context.Background(), nil)
	if err != nil || res.(control.NotifyFollowInfo).FollowHost {
		t.Fatalf("show = %+v, %v", res, err)
	}
	var ce *control.Error
	if _, err := n.handleFollowSet(context.Background(), json.RawMessage(`{}`)); !errors.As(err, &ce) || ce.Code != control.CodeBadRequest {
		t.Fatalf("set without a value = %v", err)
	}
	// Without a drop folder the instance cannot follow.
	follow := true
	raw, _ := json.Marshal(control.NotifyFollowArgs{FollowHost: &follow})
	if _, err := n.handleFollowSet(context.Background(), raw); !errors.As(err, &ce) || ce.Code != control.CodeInvalid {
		t.Fatalf("set without a drop folder = %v", err)
	}
}
