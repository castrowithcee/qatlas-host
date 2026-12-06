package hostservice

import (
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/eventdrop"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

var errFollowAllowUnreadable = control.NewError(control.CodeInternal,
	"the list of the instances that may follow the host cannot be read or stored; see the log of the host service")

func (s *server) openFollowAllow() (*notifier.FollowAllow, error) {
	a, err := notifier.OpenFollowAllow(s.stateDir)
	if err != nil {
		s.log.Error("the list of the instances that may follow the host cannot be opened", "error", err)
		return nil, errFollowAllowUnreadable
	}
	return a, nil
}

func (s *server) notifyFollowAllowed(c *call) (any, error) {
	if err := decodeNotify(c.args, &struct{}{}); err != nil {
		return nil, err
	}
	a, err := s.openFollowAllow()
	if err != nil {
		return nil, err
	}
	users, err := a.Users()
	if err != nil {
		s.log.Error("the list of the instances that may follow the host cannot be read", "error", err)
		return nil, errFollowAllowUnreadable
	}
	return control.NotifyFollowAllowedResult{Users: users}, nil
}

// notifyFollowAllow puts a rootless instance on the list or takes it off. The user must have an account and a
// name a drop folder can have; the system instance has no entry.
func (s *server) notifyFollowAllow(c *call) (any, error) {
	var args control.NotifyFollowAllowArgs
	if err := decodeNotify(c.args, &args); err != nil {
		return nil, err
	}
	if args.Allowed == nil || args.User == "" || args.User == eventdrop.SystemInstance || !eventdrop.ValidInstance(args.User) {
		return nil, badRequest()
	}
	if _, known, err := s.db.UID(args.User); err != nil {
		s.log.Error("a user of the list of the instances that may follow the host cannot be looked up", "error", err)
		return nil, errFollowAllowUnreadable
	} else if !known && *args.Allowed {
		return nil, control.NewError(control.CodeInvalid, "no such user")
	}
	a, err := s.openFollowAllow()
	if err != nil {
		return nil, err
	}
	users, err := a.Set(args.User, *args.Allowed)
	if err != nil {
		s.log.Error("the list of the instances that may follow the host cannot be stored", "error", err)
		return nil, errFollowAllowUnreadable
	}
	return control.NotifyFollowAllowedResult{Users: users}, nil
}
