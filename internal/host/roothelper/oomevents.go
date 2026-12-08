package roothelper

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// OOMEvent is one process the kernel ended because the memory was full. It holds these fields only, never the
// log line.
type OOMEvent struct {
	Time time.Time `json:"time"`
	// Program is the name of the ended process.
	Program string `json:"program"`
	// Service is the systemd unit the process ran in, such as "demo-app.service"; empty when the kernel did not
	// name a control group or it is no unit.
	Service string `json:"service"`
}

// OOMEvents is the result of oom-events, oldest first.
type OOMEvents struct {
	Events []OOMEvent `json:"events"`
	// Truncated says that more events followed; a request from the time of the last event reads on.
	Truncated bool `json:"truncated"`
}

const maxOOMEvents = 500

var (
	// oomKilled matches the line of the kernel that names the ended process, in the forms
	// "Out of memory: Killed process 123 (demo) total-vm:...", "Memory cgroup out of memory: Killed process ..."
	// and, old kernels without the prefix, "Killed process 123 (demo) total-vm:...".
	oomKilled = regexp.MustCompile(`^(?:(?:Memory cgroup o|O)ut of memory: )?Killed process (\d+) \((.+?)\)(?: .*)?$`)
	// oomKill matches the summary line that precedes it since kernel 4.19, as in
	// "oom-kill:constraint=CONSTRAINT_MEMCG,...,task_memcg=/system.slice/demo-app.service,task=demo,pid=123,uid=0".
	oomKill = regexp.MustCompile(`^oom-kill:.*,task_memcg=([^,]*),task=.*,pid=(\d+),uid=\d+$`)
	// unitComponent is a path component of a control group that names a service or scope unit.
	unitComponent = regexp.MustCompile(`^[A-Za-z0-9:_.\\@][A-Za-z0-9:_.\\@-]*\.(service|scope)$`)
)

type oomEventsArgs struct {
	// Since is a Unix time in seconds.
	Since *int64 `json:"since"`
}

func (h *Helper) oomEvents(ctx context.Context, raw json.RawMessage) (any, error) {
	var args oomEventsArgs
	if decodeStrict(raw, &args) != nil || args.Since == nil {
		return nil, errInvalid
	}
	now := h.Now()
	since := time.Unix(*args.Since, 0)
	if since.After(now) || since.Before(now.Add(-MaxLookback)) {
		return nil, errInvalid
	}
	if h.KernelJournal == nil {
		return nil, errors.New("no way to read the kernel log")
	}
	res := OOMEvents{Events: []OOMEvent{}}
	var p oomParser
	err := h.KernelJournal(ctx, since, func(line []byte) bool {
		ev, ok := p.parse(line)
		if !ok {
			return true
		}
		if len(res.Events) == maxOOMEvents {
			res.Truncated = true
			return false
		}
		res.Events = append(res.Events, ev)
		return true
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// oomParser pairs the summary line of the kernel, which names the control group, with the line that follows it
// for the same process ID.
type oomParser struct {
	pid, service string
}

// parse turns one JSON line of journalctl into an event; ok is false for any other entry.
func (p *oomParser) parse(line []byte) (OOMEvent, bool) {
	var e journalEntry
	if json.Unmarshal(line, &e) != nil {
		return OOMEvent{}, false
	}
	micros, err := strconv.ParseInt(e.Realtime, 10, 64)
	msg, ok := messageText(e.Message)
	if err != nil || !ok {
		return OOMEvent{}, false
	}
	if m := oomKill.FindStringSubmatch(msg); m != nil {
		p.pid, p.service = m[2], unitOfCgroup(m[1])
		return OOMEvent{}, false
	}
	m := oomKilled.FindStringSubmatch(msg)
	if m == nil {
		return OOMEvent{}, false
	}
	ev := OOMEvent{Time: time.UnixMicro(micros).UTC(), Program: clean(m[2])}
	if m[1] == p.pid {
		ev.Service = p.service
	}
	p.pid, p.service = "", ""
	return ev, true
}

// unitOfCgroup returns the innermost service or scope unit on the path of a control group, or "" when there is none.
func unitOfCgroup(path string) string {
	parts := strings.Split(path, "/")
	for i := len(parts) - 1; i >= 0; i-- {
		if unitComponent.MatchString(parts[i]) && len(parts[i]) <= 255 {
			return parts[i]
		}
	}
	return ""
}
