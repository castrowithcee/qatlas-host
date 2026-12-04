package doctor

import (
	"context"
	"errors"
	"strings"

	kit "github.com/castrowithcee/qatlas-kit/doctor"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The services Env.Ask can ask. An instance of a rootless engine is InstanceTarget(user).
const (
	TargetHost   = "host"
	TargetDeploy = "deploy"

	instancePrefix = "instance:"
)

// InstanceTarget names the deploy service of the rootless engine of user.
func InstanceTarget(user string) string { return instancePrefix + user }

// NoServiceReason is the reason of a check that an administrator without root could not have the service answer:
// the service does not run, does not know the command (an older version) or does not admit this user.
const NoServiceReason = "the service cannot read this for you; run 'sudo qhost doctor'"

// InstanceUser is the user of the target of an instance.
func InstanceUser(target string) (string, bool) { return strings.CutPrefix(target, instancePrefix) }

func (e Env) isRoot() bool { return e.IsRoot != nil && e.IsRoot() }

// rootOrService is the Run of a check that root does by reading files and an administrator by a read command of a
// service. Without a way to ask it is unchecked, as a check that needs root is.
func (e Env) rootOrService(title string, direct, viaService func(context.Context) ([]kit.Finding, error)) func(context.Context) ([]kit.Finding, error) {
	return func(ctx context.Context) ([]kit.Finding, error) {
		switch {
		case e.isRoot():
			return direct(ctx)
		case e.Ask == nil:
			return unchecked(title, NoRootReason), nil
		}
		return viaService(ctx)
	}
}

func unchecked(title, reason string) []kit.Finding {
	return []kit.Finding{{Severity: kit.SeverityUnchecked, Subject: title, Reason: reason}}
}

// ask calls a read command of a service. A service that does not run, does not know the command or does not admit
// the user gives a reason and no error, since the check is then unchecked; any other failure is the error.
func (e Env) ask(ctx context.Context, target, command string, result any) (reason string, err error) {
	err = e.Ask(ctx, target, command, result)
	var ce *control.Error
	switch {
	case err == nil:
		return "", nil
	case errors.Is(err, client.ErrNotRunning), errors.Is(err, client.ErrNoAccess):
		return NoServiceReason, nil
	case errors.As(err, &ce) && (ce.Code == control.CodeUnknownCommand || ce.Code == control.CodeNoAccess || ce.Code == control.CodeNotAdmin):
		return NoServiceReason, nil
	}
	return "", err
}
