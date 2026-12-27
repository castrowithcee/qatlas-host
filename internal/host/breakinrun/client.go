package breakinrun

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"time"
)

// ErrNotSent is wrapped by the error of an order that did not reach the reaction, so nothing was changed.
var ErrNotSent = errors.New("the reaction cannot be reached")

// Client hands one order to the reaction. Socket is its path; empty means DefaultSocket.
type Client struct{ Socket string }

// React waits until the order is done. An *Error or ErrNotSent means that nothing was changed; with any other error it is
// unclear.
func (c Client) React(ctx context.Context, o Order) (Outcome, error) {
	data, err := json.Marshal(o)
	if err == nil && len(data) > maxRequest {
		err = errors.New("the order is too large")
	}
	if err != nil {
		return Outcome{}, errors.Join(ErrNotSent, err)
	}
	ctx, cancel := context.WithTimeout(ctx, RunTimeout+30*time.Second)
	defer cancel()
	var d net.Dialer
	conn, err := d.DialContext(ctx, "unix", cmp.Or(c.Socket, DefaultSocket))
	if err != nil {
		return Outcome{}, fmt.Errorf("%w: %w", ErrNotSent, err)
	}
	defer func() { _ = conn.Close() }()
	defer context.AfterFunc(ctx, func() { _ = conn.Close() })()
	if _, err = conn.Write(data); err == nil {
		err = conn.(*net.UnixConn).CloseWrite()
	}
	var raw []byte
	if err == nil {
		raw, err = io.ReadAll(io.LimitReader(conn, maxResponse+1))
	}
	if err != nil {
		return Outcome{}, fmt.Errorf("reaction to a suspicion: %w", err)
	}
	var resp response
	if err := decodeStrict(raw, &resp); err != nil {
		return Outcome{}, fmt.Errorf("reaction to a suspicion: unreadable answer: %w", err)
	}
	switch {
	case resp.Error != "":
		return Outcome{}, &Error{Code: resp.Error}
	case resp.Outcome == nil:
		return Outcome{}, errors.New("reaction to a suspicion: an answer without an outcome")
	}
	return *resp.Outcome, nil
}
