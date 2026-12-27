package loginsession

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

const listed = `{"type":"a(susso)","data":[[["8461",1000,"demo-admin","","/org/freedesktop/login1/session/_38461"],["c2",1001,"demo-user","seat0","/org/freedesktop/login1/session/c2"]]]}`

func properties(id, user, rest string) string {
	return `{"type":"a{sv}","data":[{"Id":{"type":"s","data":"` + id + `"},"Name":{"type":"s","data":"` + user + `"},` + rest + `}]}`
}

// logind answers as busctl of systemd 259 does.
func logind(gone *bool) Bus {
	return func(_ context.Context, args ...string) ([]byte, error) {
		all := strings.Join(args, " ")
		switch {
		case strings.HasSuffix(all, "ListSessions"):
			if gone != nil && *gone {
				return []byte(strings.Replace(listed, `,["c2",1001,"demo-user","seat0","/org/freedesktop/login1/session/c2"]`, "", 1)), nil
			}
			return []byte(listed), nil
		case strings.Contains(all, "/session/_38461 "):
			return []byte(properties("8461", "demo-admin", `"User":{"type":"(uo)","data":[1000,"/org/freedesktop/login1/user/_1000"]},`+
				`"Timestamp":{"type":"t","data":1797650781162516},"Remote":{"type":"b","data":true},"RemoteHost":{"type":"s","data":"192.0.2.7"},`+
				`"Leader":{"type":"u","data":1071266},"Class":{"type":"s","data":"user"},"State":{"type":"s","data":"active"}`)), nil
		case gone != nil:
			*gone = true
			return nil, errors.New("exit status 1")
		}
		return nil, errors.New("exit status 1")
	}
}

func TestListReadsEverySessionAndLeavesOutTheOneThatEnds(t *testing.T) {
	gone := false
	got, err := List(context.Background(), logind(&gone))
	want := []Session{{ID: "8461", User: "demo-admin", UID: 1000, Start: time.UnixMicro(1797650781162516).UTC(), Leader: 1071266,
		Class: "user", State: "active", Remote: true, RemoteHost: "192.0.2.7"}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("%+v %v", got, err)
	}
	// A session that is there and cannot be read must not look like one that is not there.
	if got, err := List(context.Background(), logind(nil)); err == nil {
		t.Fatalf("an incomplete list: %+v", got)
	}
}

func TestListRefusesAnotherForm(t *testing.T) {
	for _, answer := range []string{``, `{}`, `{"data":[]}`, `{"data":[[["1"]]]}`, `{"data":[[["-1",0,"root","","/org/freedesktop/login1/session/_31"]]]}`,
		`{"data":[[["1",0,"root","","/org/freedesktop/systemd1"]]]}`} {
		if got, err := List(context.Background(), func(context.Context, ...string) ([]byte, error) { return []byte(answer), nil }); err == nil {
			t.Errorf("%q: %+v", answer, got)
		}
	}
}

func TestOnlyTheLoginOfAPersonIsALogin(t *testing.T) {
	for class, want := range map[string]bool{"user": true, "user-early": true, "user-light": true, "manager": false, "background": false, "greeter": false, "": false} {
		if got := (Session{Class: class}).Login(); got != want {
			t.Errorf("%q: %v", class, got)
		}
	}
}
