package updates

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/castrowithcee/qatlas-kit/httpx"

	"github.com/castrowithcee/qatlas-host/internal/registry"
)

// cause is why a registry listing failed, for the log. It never reaches the stored result.
type cause struct {
	class      string // one of the class names below, empty when the listing did not fail
	status     int    // HTTP status of the answer, zero when there was none
	retryAfter time.Duration
}

const (
	classRateLimited   = "rate-limited"
	classUnreachable   = "unreachable"
	classTimeout       = "timeout"
	classServerError   = "server-error"
	classInvalidAnswer = "invalid-answer"
	classUnauthorized  = "unauthorized"
	classNotFound      = "not-found"
	classNoCredential  = "no-credential"
)

// serverError tells whether the answer is a 5xx the kit does not map to unreachable or timeout.
func serverError(he *httpx.Error, status int) bool {
	return he.Class == httpx.ClassRemoteError && status >= http.StatusInternalServerError
}

// causeOf names the class and status of a failed listing.
func causeOf(ctx context.Context, err error) cause {
	c := cause{status: registry.Status(err), retryAfter: registry.RetryAfter(err)}
	var he *httpx.Error
	if !errors.As(err, &he) {
		c.class = classInvalidAnswer
		if ctx.Err() != nil {
			c.class = classTimeout
		}
		return c
	}
	switch he.Class {
	case httpx.ClassAuth, httpx.ClassPermission:
		c.class = classUnauthorized
	case httpx.ClassNotFound:
		c.class = classNotFound
	case httpx.ClassRateLimited:
		c.class = classRateLimited
	case httpx.ClassTimeout:
		c.class = classTimeout
	case httpx.ClassUnreachable:
		c.class = classUnreachable
	default:
		c.class = classInvalidAnswer
		if serverError(he, c.status) {
			c.class = classServerError
		}
	}
	return c
}

// logFailure writes the line for a listing that failed for a variable. The URL, headers and registry text never
// enter it.
func (d *Detector) logFailure(stack, variable, image, host string, c cause) {
	if d.Logger == nil || c.class == "" {
		return
	}
	args := []any{"stack", stack, "variable", variable, "image", image, "registry", host, "class", c.class}
	if c.status > 0 {
		args = append(args, "status", c.status)
	}
	if c.retryAfter > 0 {
		args = append(args, "retry_after", c.retryAfter.String())
	}
	d.Logger.Warn("registry check failed", args...)
}
