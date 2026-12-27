package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/loginsession"
)

// ActionSessionEnd ends one login of a user, named by the ID of its session in systemd-logind and by its beginning, so
// that a session that took the place of the named one is never hit.
const ActionSessionEnd = "session.end"

const (
	stepEndSession = "session-end"

	// sessionTermWait is how long the programs of the session get to end by themselves, sessionKillWait how long the end
	// is waited for after that.
	sessionTermWait = 5 * time.Second
	sessionKillWait = 10 * time.Second
	sessionPoll     = 100 * time.Millisecond
)

// RegisterSessionActions adds the action that ends a session; h finds the login of the caller.
func RegisterSessionActions(r *Registry, h LoginHost) error {
	return r.Register(Definition{ID: ActionSessionEnd, Plan: func(args []string, _ []byte) (Plan, error) { return h.planEndSession(args) }})
}

// SessionStart is the beginning of a session as the arguments of ActionSessionEnd name it.
func SessionStart(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

// SessionEndArgs builds the arguments of ActionSessionEnd.
func SessionEndArgs(user, id string, start time.Time) []string {
	return []string{user, id, SessionStart(start)}
}

type sessionRef struct {
	User  string    `json:"user"`
	ID    string    `json:"id"`
	Start time.Time `json:"start"`
}

func sessionEndArgs(args []string) (sessionRef, error) {
	if len(args) != 3 {
		return sessionRef{}, Argf("%s needs a user, the ID of a session and its beginning", ActionSessionEnd)
	}
	if err := checkName("user", args[0]); err != nil {
		return sessionRef{}, err
	}
	if !loginsession.ValidID(args[1]) {
		return sessionRef{}, Argf("%q is not the ID of a session", args[1])
	}
	start, err := time.Parse(time.RFC3339Nano, args[2])
	if err != nil || start.UnixMicro() <= 0 {
		return sessionRef{}, Argf("%q is not the beginning of a session, such as 2026-01-02T15:04:05.123456Z", args[2])
	}
	return sessionRef{User: args[0], ID: args[1], Start: start.UTC()}, nil
}

func (h LoginHost) planEndSession(args []string) (Plan, error) {
	ref, err := sessionEndArgs(args)
	if err != nil {
		return Plan{}, err
	}
	return Plan{
		Sentence: fmt.Sprintf("End the login session %s of %s that began at %s (UTC): the login is cut off and every program it started ends, "+
			"also one left running in the background such as tmux. Every other session of %s stays. Services of %s stay too, unless this was "+
			"the last session: then the system stops them as after every logout, except with lingering. %s can log in again. This cannot be undone.",
			ref.ID, ref.User, ref.Start.Format("2006-01-02 15:04:05"), ref.User, ref.User, ref.User),
		Commands:      []Command{{Argv: append([]string{stepEndSession}, SessionEndArgs(ref.User, ref.ID, ref.Start)...), Builtin: true}},
		NotReversible: "an ended session cannot be brought back",
		Capture: func(ctx context.Context) (json.RawMessage, error) {
			sessions, err := h.Sessions(ctx)
			if err != nil {
				return nil, Refusef("the sessions of this host cannot be read, so nothing is ended: %v", err)
			}
			there, err := ref.find(sessions)
			if err != nil {
				return nil, err
			}
			if !there {
				return nil, Refusef("nothing to change: session %s of %s has ended already", ref.ID, ref.User)
			}
			if err := h.refuseOwnSession(ctx, ref.ID, sessions); err != nil {
				return nil, err
			}
			return json.Marshal(ref)
		},
	}, nil
}

// find reports whether the named session is there. Another session under its ID is a refusal.
func (r sessionRef) find(sessions []loginsession.Session) (bool, error) {
	for _, s := range sessions {
		switch {
		case s.ID != r.ID:
			continue
		case s.User != r.User || !s.Start.Equal(r.Start):
			return false, Refusef("session %s is not the named one: it belongs to %s and began at %s. Nothing was ended", r.ID, s.User, SessionStart(s.Start))
		case !s.Login():
			return false, Refusef("session %s is no login of %s but holds services or jobs, which are not ended here", r.ID, r.User)
		}
		return true, nil
	}
	return false, nil
}

// sessionOps is what the step does to the host; tests replace it.
type sessionOps struct {
	list func(ctx context.Context) ([]loginsession.Session, error)
	// loginctl runs loginctl with the arguments.
	loginctl           func(ctx context.Context, args ...string) error
	termWait, killWait time.Duration
}

func systemSessionOps() sessionOps {
	return sessionOps{
		list: DefaultLoginHost().Sessions,
		loginctl: func(ctx context.Context, args ...string) error {
			ctx, cancel := context.WithTimeout(ctx, endLoginctlWait)
			defer cancel()
			out, err := systemCommand(ctx, Command{Argv: append([]string{"loginctl"}, args...)}).CombinedOutput()
			if errors.As(err, new(*exec.ExitError)) {
				return fmt.Errorf("loginctl %s: %w: %.200s", args[0], err, out)
			}
			return err
		},
		termWait: sessionTermWait, killWait: sessionKillWait,
	}
}

// runEndSession ends the session after it checked again that it is the named one. logind asks the programs to end; what is
// left after a moment, also a session that was closing before, which logind does not stop again, is killed.
func runEndSession(ctx context.Context, c Command, o sessionOps) error {
	ref, err := sessionEndArgs(c.Argv[1:])
	if err != nil {
		return err
	}
	for _, step := range []struct {
		args []string
		wait time.Duration
	}{{[]string{"terminate-session", ref.ID}, o.termWait}, {[]string{"kill-session", "--signal=SIGKILL", ref.ID}, o.killWait}} {
		there, err := o.there(ctx, ref)
		if err != nil || !there {
			return err
		}
		// A session that ends by itself in between makes loginctl fail, so only what is left counts.
		runErr := o.loginctl(ctx, step.args...)
		if there, err = o.waitGone(ctx, ref, step.wait); err != nil || !there {
			return err
		}
		if runErr != nil {
			return runErr
		}
	}
	return fmt.Errorf("session %s of %s still has running programs", ref.ID, ref.User)
}

func (o sessionOps) there(ctx context.Context, ref sessionRef) (bool, error) {
	sessions, err := o.list(ctx)
	if err != nil {
		return false, err
	}
	return ref.find(sessions)
}

func (o sessionOps) waitGone(ctx context.Context, ref sessionRef, wait time.Duration) (there bool, err error) {
	deadline := time.Now().Add(wait)
	for {
		if there, err = o.there(ctx, ref); err != nil || !there || !time.Now().Before(deadline) {
			return there, err
		}
		time.Sleep(sessionPoll)
	}
}
