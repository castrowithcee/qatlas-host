package roothelper

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/persistence"
)

// Client sends one request per connection to the helper.
type Client struct {
	// Socket is the path of the helper socket; empty means DefaultSocket.
	Socket string
}

// AuthEvents asks for the login attempts over SSH since a point in time.
func (c Client) AuthEvents(ctx context.Context, since time.Time) (AuthEvents, error) {
	var res AuthEvents
	s := since.Unix()
	err := c.call(ctx, TaskAuthEvents, authEventsArgs{Since: &s}, &res)
	return res, err
}

// OOMEvents asks for the processes the kernel ended because the memory was full, since a point in time.
func (c Client) OOMEvents(ctx context.Context, since time.Time) (OOMEvents, error) {
	var res OOMEvents
	s := since.Unix()
	err := c.call(ctx, TaskOOMEvents, oomEventsArgs{Since: &s}, &res)
	return res, err
}

// Fail2banBans asks for the addresses fail2ban blocks.
func (c Client) Fail2banBans(ctx context.Context) (Fail2banBans, error) {
	var res Fail2banBans
	err := c.call(ctx, TaskFail2banBans, nil, &res)
	return res, err
}

// SSHKeys asks for the fingerprints in the authorized_keys files of all local users.
func (c Client) SSHKeys(ctx context.Context) (SSHKeys, error) {
	var res SSHKeys
	err := c.call(ctx, TaskSSHKeys, nil, &res)
	return res, err
}

// Admins asks for the administrators who can still log in.
func (c Client) Admins(ctx context.Context) (Admins, error) {
	var res Admins
	err := c.call(ctx, TaskAdmins, nil, &res)
	return res, err
}

// Persistence asks for what makes a program run again by itself or with the rights of root.
func (c Client) Persistence(ctx context.Context) (persistence.Report, error) {
	var res persistence.Report
	err := c.call(ctx, TaskPersistence, nil, &res)
	return res, err
}

// PairStation asks to swap the valid invitation of the control station id of role for its ssh-ed25519 public key blob
// and, unless they are empty, the recipient of the backup keys of this host and the voucher of the invitation for the key.
func (c Client) PairStation(ctx context.Context, id, key, role, recipient, voucher string) error {
	var res struct{}
	args := newStationArgs(id, key, role)
	args.Escrow, args.Voucher = recipient, voucher
	return c.call(ctx, TaskStationPair, args, &res)
}

// RekeyStation asks to swap the key in the line of the control station id of role for its new ssh-ed25519 public key
// blob.
func (c Client) RekeyStation(ctx context.Context, id, key, role string) error {
	var res struct{}
	return c.call(ctx, TaskStationRekey, newStationArgs(id, key, role), &res)
}

func newStationArgs(id, key, role string) stationArgs {
	if role == hostchange.StationRoleRead {
		role = ""
	}
	return stationArgs{ID: id, Key: key, Role: role}
}

// SweepInvitations asks to remove the expired invitations of the control stations.
func (c Client) SweepInvitations(ctx context.Context) (StationSweep, error) {
	var res StationSweep
	err := c.call(ctx, TaskStationSweep, nil, &res)
	return res, err
}

func (c Client) call(ctx context.Context, task string, args, result any) error {
	req := Request{Task: task}
	if args != nil {
		data, err := json.Marshal(args)
		if err != nil {
			return err
		}
		req.Args = data
	}
	data, err := json.Marshal(req)
	if err != nil {
		return err
	}
	socket := c.Socket
	if socket == "" {
		socket = DefaultSocket
	}
	var d net.Dialer
	conn, err := d.DialContext(ctx, "unix", socket)
	if err != nil {
		return fmt.Errorf("root helper: %w", err)
	}
	defer conn.Close()
	defer context.AfterFunc(ctx, func() { _ = conn.Close() })()
	answer, err := exchange(conn.(*net.UnixConn), data)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return fmt.Errorf("root helper: %w", err)
	}
	var resp Response
	if err := json.Unmarshal(answer, &resp); err != nil {
		return fmt.Errorf("root helper: unreadable answer: %w", err)
	}
	if resp.Error != "" {
		return &Error{Code: resp.Error}
	}
	if err := json.Unmarshal(resp.Result, result); err != nil {
		return fmt.Errorf("root helper: unreadable result: %w", err)
	}
	return nil
}

// exchange writes the request, ends it by closing the writing side and reads the bounded answer.
func exchange(conn *net.UnixConn, request []byte) ([]byte, error) {
	if _, err := conn.Write(request); err != nil {
		return nil, err
	}
	if err := conn.CloseWrite(); err != nil {
		return nil, err
	}
	answer, err := io.ReadAll(io.LimitReader(conn, MaxResponseBytes+1))
	if err != nil {
		return nil, err
	}
	if len(answer) > MaxResponseBytes {
		return nil, errors.New("the answer is above the size limit")
	}
	return answer, nil
}
