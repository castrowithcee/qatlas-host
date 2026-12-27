package roothelper

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"runtime"
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/loginsession"
	"github.com/castrowithcee/qatlas-host/internal/host/persistence"
)

// Helper runs the tasks. Its fields are the only ways a task reaches the host, so tests replace them.
type Helper struct {
	// Host reads passwd and the users' authorized_keys files.
	Host *hostadmin.Host
	// Journal reads the entries of sshd from the system journal.
	Journal Journal
	// Sessions lists the sessions of systemd-logind; nil leaves the logins without one.
	Sessions func(ctx context.Context) ([]loginsession.Session, error)
	// KernelJournal reads the messages of the kernel from the system journal.
	KernelJournal Journal
	// Fail2ban runs fail2ban-client, whose socket only root may open.
	Fail2ban Fail2banClient
	// Persistence looks for units, cron jobs, accounts and libraries that make a program run; nil means the task fails.
	Persistence func(ctx context.Context) (persistence.Report, error)
	// Now supplies the time a request is checked against.
	Now func() time.Time
	// Log receives one line per run, without the result itself.
	Log io.Writer
	// Restrict lowers the capabilities of the process to exactly the given ones before a task runs. A nil
	// Restrict means no task runs.
	Restrict func(keep []int) error
	// Peer returns the user ID of the process on the other end of a connection; nil refuses every connection.
	Peer func(conn net.Conn) (uint32, error)
	// Allowed are the user IDs that may order a task besides root.
	Allowed []uint32
	// Changes opens the runner of the journaled changes for the task revert; nil means it does not run.
	Changes func() (*hostchange.Runner, error)
	// Orders removes the order of a change once the task revert is done with it.
	Orders Orders
	// Stations changes the key file of the control stations; nil means the tasks on it fail.
	Stations StationKeys
}

// New returns a Helper for the real host that logs to log and serves root and the users in allowed.
func New(log io.Writer, allowed ...uint32) *Helper {
	return &Helper{Host: hostadmin.NewHost(true), Journal: ReadJournal, KernelJournal: ReadKernelJournal, Fail2ban: ReadFail2ban, Now: time.Now, Log: log,
		Sessions: func(ctx context.Context) ([]loginsession.Session, error) {
			return loginsession.List(ctx, loginsession.System)
		},
		Restrict: RestrictCapabilities, Peer: PeerUID, Allowed: allowed}
}

type task func(h *Helper, ctx context.Context, args json.RawMessage) (any, error)

// tasks is the fixed list of the helper.
var tasks = map[string]task{
	TaskAdmins:       (*Helper).admins,
	TaskAuthEvents:   (*Helper).authEvents,
	TaskFail2banBans: (*Helper).fail2banBans,
	TaskOOMEvents:    (*Helper).oomEvents,
	TaskPersistence:  (*Helper).persistence,
	TaskSSHKeys:      (*Helper).sshKeys,
	TaskStationPair:  (*Helper).stationPair,
	TaskStationRekey: (*Helper).stationRekey,
	TaskStationSweep: (*Helper).stationSweep,
}

// refusalCodes are the errors of a task that answer with their own code instead of CodeFailed.
var refusalCodes = map[error]string{errInvalid: CodeInvalidRequest, ErrNoInvitation: CodeNoInvitation, ErrKeyInUse: CodeKeyInUse,
	ErrNoStation: CodeNoStation}

// ServeConn is Serve for a connection of the helper socket, after it has checked that root or an allowed user is
// on the other end. This is a second border next to the rights of the socket. A refused caller gets no task run.
func (h *Helper) ServeConn(ctx context.Context, conn net.Conn) error {
	uid, err := uint32(0), errors.New("no way to read the caller")
	if h.Peer != nil {
		uid, err = h.Peer(conn)
	}
	if err != nil || (uid != 0 && !slices.Contains(h.Allowed, uid)) {
		if err != nil {
			h.logf("refused a connection: caller unknown: %v", err)
		} else {
			h.logf("refused a connection from user ID %d", uid)
		}
		// The request is read and dropped, so that closing with it unread does not reset the connection.
		_, _ = io.Copy(io.Discard, io.LimitReader(conn, MaxRequestBytes+1))
		data, _ := json.Marshal(Response{Error: CodeRefused})
		_, err = conn.Write(data)
		return err
	}
	return h.Serve(ctx, conn, conn)
}

// Serve reads one request from in, runs its task and writes the answer to out.
func (h *Helper) Serve(ctx context.Context, in io.Reader, out io.Writer) error {
	name, resp := h.answer(ctx, in)
	data, err := json.Marshal(resp)
	if err == nil && len(data) > MaxResponseBytes {
		err = fmt.Errorf("the result has %d bytes, more than %d", len(data), MaxResponseBytes)
	}
	if err != nil {
		h.logf("task %s failed: %v", name, err)
		resp = Response{Error: CodeFailed}
		data, _ = json.Marshal(resp)
	}
	outcome := "ok"
	if resp.Error != "" {
		outcome = resp.Error
	}
	h.logf("task %s: %s", name, outcome)
	_, err = out.Write(data)
	return err
}

// answer returns the task name for the log, never a name the request made up, and the answer.
func (h *Helper) answer(ctx context.Context, in io.Reader) (string, Response) {
	raw, err := io.ReadAll(io.LimitReader(in, MaxRequestBytes+1))
	if err != nil || len(raw) > MaxRequestBytes {
		return "-", Response{Error: CodeInvalidRequest}
	}
	var req Request
	if err := decodeStrict(raw, &req); err != nil {
		return "-", Response{Error: CodeInvalidRequest}
	}
	run, ok := tasks[req.Task]
	if !ok {
		return "-", Response{Error: CodeUnknownTask}
	}
	if err := h.lower(req.Task); err != nil {
		h.logf("task %s failed: lowering the capabilities: %v", req.Task, err)
		return req.Task, Response{Error: CodeFailed}
	}
	result, err := run(h, ctx, req.Args)
	for refusal, code := range refusalCodes {
		if errors.Is(err, refusal) {
			return req.Task, Response{Error: code}
		}
	}
	if err != nil {
		h.logf("task %s failed: %v", req.Task, err)
		return req.Task, Response{Error: CodeFailed}
	}
	data, err := json.Marshal(result)
	if err != nil {
		h.logf("task %s failed: %v", req.Task, err)
		return req.Task, Response{Error: CodeFailed}
	}
	return req.Task, Response{Result: data}
}

// lower keeps the calling goroutine on its thread and lowers the capabilities to those of the task. The capabilities
// are per thread, and the programs a task starts inherit them from it. The thread is never unlocked: the process
// ends with the task, and no other work may run on it.
func (h *Helper) lower(task string) error {
	runtime.LockOSThread()
	if h.Restrict == nil {
		return errors.New("no way to lower the capabilities")
	}
	return h.Restrict(taskCaps[task])
}

func (h *Helper) logf(format string, args ...any) {
	if h.Log != nil {
		_, _ = fmt.Fprintf(h.Log, format+"\n", args...)
	}
}
