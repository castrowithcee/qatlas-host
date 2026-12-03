package registry

import (
	"errors"

	"github.com/castrowithcee/qatlas-kit/httpx"
)

// statusError is the failure for an HTTP answer, with the status the registry sent.
type statusError struct {
	error
	status int
}

func (e statusError) Unwrap() error { return e.error }

func (c *Client) statusError(op string, status int, repo Repo) error {
	return statusError{httpx.ClassifyStatus(op, status, c.statusTexts(repo)), status}
}

// Status is the HTTP status of the registry answer that caused err; zero when err has none, such as a failed
// connection.
func Status(err error) int {
	var se statusError
	if errors.As(err, &se) {
		return se.status
	}
	return 0
}
