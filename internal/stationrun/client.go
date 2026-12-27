package stationrun

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/stationorder"
	"github.com/castrowithcee/qatlas-host/internal/stationperms"
)

// ErrNotSent is wrapped by the error of a request that did not reach the runner, so nothing was run.
var ErrNotSent = errors.New("the station runner cannot be reached")

// Client sends one request per connection to the runner.
type Client struct {
	// Socket and NetSocket are the paths of the sockets; empty means DefaultSocket and DefaultNetSocket.
	Socket, NetSocket string
}

// Run hands over the signed order of station as it is, with the text of the profile for an order about one. An *Error or ErrNotSent means that nothing was run; with any
// other error it is unclear. The order goes to the runner its action belongs to, which checks that again.
func (c Client) Run(ctx context.Context, station string, order, profile []byte) (State, error) {
	socket := cmp.Or(c.Socket, DefaultSocket)
	if stationperms.NeedsNetwork(stationorder.ActionOf(order)) {
		socket = cmp.Or(c.NetSocket, DefaultNetSocket)
	}
	var res State
	err := call(ctx, socket, request{Task: TaskRun, Station: station, Order: order, Profile: profile}, &res)
	return res, err
}

// State asks how the order number of station stands.
func (c Client) State(ctx context.Context, station, number string) (State, error) {
	var res State
	err := c.call(ctx, request{Task: TaskState, Station: station, Number: number}, &res)
	return res, err
}

// List asks for the latest orders of station.
func (c Client) List(ctx context.Context, station string) (control.StationOrdersResult, error) {
	var res control.StationOrdersResult
	err := c.call(ctx, request{Task: TaskList, Station: station}, &res)
	return res, err
}

// Open asks for the outcomes that are not told yet.
func (c Client) Open(ctx context.Context) ([]Outcome, error) {
	var res outcomes
	err := c.call(ctx, request{Task: TaskOpen}, &res)
	return res.Outcomes, err
}

// Logged and Reported mark the outcome of an order.
func (c Client) Logged(ctx context.Context, number string) error {
	return c.call(ctx, request{Task: TaskLogged, Numbers: []string{number}}, &struct{}{})
}

func (c Client) Reported(ctx context.Context, number string) error {
	return c.call(ctx, request{Task: TaskReported, Numbers: []string{number}}, &struct{}{})
}

func (c Client) call(ctx context.Context, req request, result any) error {
	return call(ctx, cmp.Or(c.Socket, DefaultSocket), req, result)
}

func call(ctx context.Context, socket string, req request, result any) error {
	data, err := json.Marshal(req)
	if err == nil && len(data) > req.limit() {
		err = errors.New("the request is too large")
	}
	if err != nil {
		return errors.Join(ErrNotSent, err)
	}
	ctx, cancel := context.WithTimeout(ctx, AnswerTimeout)
	defer cancel()
	var d net.Dialer
	conn, err := d.DialContext(ctx, "unix", socket)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrNotSent, err)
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
		return fmt.Errorf("station runner: %w", err)
	}
	var resp response
	if err := control.DecodeStrict(raw, &resp); err != nil {
		return fmt.Errorf("station runner: unreadable answer: %w", err)
	}
	if resp.Error != "" {
		return &Error{Code: resp.Error}
	}
	if err := json.Unmarshal(resp.Result, result); err != nil {
		return fmt.Errorf("station runner: unreadable result: %w", err)
	}
	return nil
}
