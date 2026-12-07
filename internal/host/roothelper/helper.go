package roothelper

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
)

// Helper runs the tasks. Its fields are the only ways a task reaches the host, so tests replace them.
type Helper struct {
	// Host reads passwd and the users' authorized_keys files.
	Host *hostadmin.Host
	// Journal reads the entries of sshd from the system journal.
	Journal Journal
	// Now supplies the time a request is checked against.
	Now func() time.Time
	// Log receives one line per run, without the result itself.
	Log io.Writer
}

// New returns a Helper for the real host that logs to log.
func New(log io.Writer) *Helper {
	return &Helper{Host: hostadmin.NewHost(true), Journal: ReadJournal, Now: time.Now, Log: log}
}

type task func(h *Helper, ctx context.Context, args json.RawMessage) (any, error)

// tasks is the fixed list of the helper.
var tasks = map[string]task{
	TaskAuthEvents: (*Helper).authEvents,
	TaskSSHKeys:    (*Helper).sshKeys,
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
	result, err := run(h, ctx, req.Args)
	if errors.Is(err, errInvalid) {
		return req.Task, Response{Error: CodeInvalidRequest}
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

func (h *Helper) logf(format string, args ...any) {
	if h.Log != nil {
		_, _ = fmt.Fprintf(h.Log, format+"\n", args...)
	}
}
