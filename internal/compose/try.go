package compose

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// tryTimeout bounds the one request of Try.
const tryTimeout = 10 * time.Second

// Answer is what one request of Try got. It holds the status and whether the texts of the check were found,
// never a byte of the response. Failure is a fixed text when there was no answer; Status is then 0.
type Answer struct {
	Status int
	// ContainsFound and ExcludesFound are nil when the check has no such text or there was no answer.
	ContainsFound, ExcludesFound *bool
	Failure                      string
}

// Try makes one request of the HTTP check h at the first running container of its service in the project and
// reports what came back. The address is resolved from the engine for the service and port of h, so only a
// container of the stack is reached. h must name a service.
func (k *Checker) Try(ctx context.Context, project string, h stacks.HTTPCheck) Answer {
	if h.Service == "" {
		return Answer{Failure: "the check names no service"}
	}
	urls, err := k.targets(ctx, project, h)
	if err != nil {
		return Answer{Failure: err.Error()}
	}
	c := k.client(h.Scheme == stacks.SchemeHTTPS)
	defer c.CloseIdleConnections()
	rctx, cancel := context.WithTimeout(ctx, tryTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(rctx, http.MethodGet, urls[0], nil)
	if err != nil {
		return Answer{Failure: "invalid request"}
	}
	resp, err := c.Do(req)
	if err != nil {
		return Answer{Failure: "the service did not answer"}
	}
	defer func() { _ = resp.Body.Close() }()
	a := Answer{Status: resp.StatusCode}
	// The body is untrusted: it is only searched.
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxProbeBody))
	if err != nil && !errors.Is(err, io.EOF) {
		a.Failure = "reading the response failed"
		return a
	}
	found := func(text string) *bool {
		if text == "" {
			return nil
		}
		b := bytes.Contains(body, []byte(text))
		return &b
	}
	a.ContainsFound, a.ExcludesFound = found(h.Contains), found(h.Excludes)
	return a
}
