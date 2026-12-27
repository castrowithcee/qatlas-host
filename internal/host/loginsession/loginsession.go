// Package loginsession reads the sessions systemd-logind keeps, one for each login on the host, over its D-Bus interface.
// It changes nothing.
package loginsession

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Session is one session as logind describes it.
type Session struct {
	ID   string
	User string
	UID  int
	// Start is when the session began, in microseconds. With the ID it names one session for good: an ID may come back
	// after a restart of the host.
	Start time.Time
	// Leader is the process that opened the session, for SSH the sshd process of the connection.
	Leader int
	Class  string
	State  string
	Remote bool
	// RemoteHost is the address the login came from, or its name where sshd looks names up (UseDNS).
	RemoteHost string
}

// Login reports whether a login of a person opened the session, not a cron job, a login screen or the service manager of
// the user, which is a session of its own since systemd 256.
func (s Session) Login() bool { return strings.HasPrefix(s.Class, "user") }

// Closing reports whether the login is over and only processes it left behind hold the session.
func (s Session) Closing() bool { return s.State == "closing" }

// Bus runs busctl with the arguments and returns its standard output.
type Bus func(ctx context.Context, args ...string) ([]byte, error)

const (
	service = "org.freedesktop.login1"
	manager = "/org/freedesktop/login1"
)

var sessionPath = regexp.MustCompile(`^/org/freedesktop/login1/session/[A-Za-z0-9_]+$`)

// System is the Bus of the host.
func System(ctx context.Context, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/bin/busctl", args...)
	cmd.Env = []string{"LC_ALL=C"}
	return cmd.Output()
}

func call(ctx context.Context, bus Bus, out any, args ...string) error {
	data, err := bus(ctx, append([]string{"--system", "--json=short", "call", service}, args...)...)
	if err != nil {
		return err
	}
	var reply struct {
		Data []json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(data, &reply); err != nil {
		return err
	}
	if len(reply.Data) != 1 {
		return errors.New("an answer of an unexpected form")
	}
	return json.Unmarshal(reply.Data[0], out)
}

// paths returns the objects of the sessions by ID.
func paths(ctx context.Context, bus Bus) (ids []string, objects map[string]string, err error) {
	var rows [][]any
	if err := call(ctx, bus, &rows, manager, service+".Manager", "ListSessions"); err != nil {
		return nil, nil, err
	}
	objects = map[string]string{}
	for _, r := range rows {
		if len(r) != 5 {
			return nil, nil, errors.New("a list of sessions of an unexpected form")
		}
		id, _ := r[0].(string)
		object, _ := r[4].(string)
		if !ValidID(id) || !sessionPath.MatchString(object) {
			return nil, nil, errors.New("a list of sessions of an unexpected form")
		}
		ids, objects[id] = append(ids, id), object
	}
	return ids, objects, nil
}

var idForm = regexp.MustCompile(`^[A-Za-z0-9]{1,32}$`)

// ValidID reports whether id has the form logind gives the ID of a session.
func ValidID(id string) bool { return idForm.MatchString(id) }

// List returns the sessions that are there now. A session that ends while it is read is left out; one that is there and
// cannot be read is an error, so that nobody takes the list for complete.
func List(ctx context.Context, bus Bus) ([]Session, error) {
	ids, objects, err := paths(ctx, bus)
	if err != nil {
		return nil, fmt.Errorf("read the sessions of systemd-logind: %w", err)
	}
	var out []Session
	for _, id := range ids {
		s, err := read(ctx, bus, objects[id])
		if err != nil {
			now, _, lerr := paths(ctx, bus)
			if lerr == nil && !slices.Contains(now, id) {
				continue
			}
			return nil, fmt.Errorf("read the session %s of systemd-logind: %w", id, err)
		}
		out = append(out, s)
	}
	return out, nil
}

func read(ctx context.Context, bus Bus, object string) (Session, error) {
	var p map[string]struct {
		Data json.RawMessage `json:"data"`
	}
	if err := call(ctx, bus, &p, object, "org.freedesktop.DBus.Properties", "GetAll", "s", service+".Session"); err != nil {
		return Session{}, err
	}
	var s Session
	var user []json.RawMessage
	var micros int64
	for name, into := range map[string]any{"Id": &s.ID, "Name": &s.User, "User": &user, "Timestamp": &micros, "Leader": &s.Leader,
		"Class": &s.Class, "State": &s.State, "Remote": &s.Remote, "RemoteHost": &s.RemoteHost} {
		if err := json.Unmarshal(p[name].Data, into); err != nil {
			return Session{}, fmt.Errorf("%s: %w", name, err)
		}
	}
	if len(user) != 2 || json.Unmarshal(user[0], &s.UID) != nil {
		return Session{}, errors.New("User: an unexpected form")
	}
	s.Start = time.UnixMicro(micros).UTC()
	return s, nil
}
