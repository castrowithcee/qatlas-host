package roothelper

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-host/internal/host/rootresult"
)

// The answers live in rootresult, which the wire protocol reads without this package.
type (
	AuthEvent  = rootresult.AuthEvent
	AuthEvents = rootresult.AuthEvents
)

const (
	// MaxLookback is how far back auth-events reads.
	MaxLookback = 31 * 24 * time.Hour
	maxEvents   = 2000
	// maxFieldBytes is the length sshd itself cuts a user name to.
	maxFieldBytes = 100
)

// sshdAuth matches the line sshd writes for a finished attempt, as in
// "Failed password for invalid user demo from 192.0.2.1 port 50000 ssh2" or
// "Accepted publickey for demo from 192.0.2.1 port 50000 ssh2: ED25519 SHA256:...". The name of a valid user
// has no space; the name of an invalid one comes from the client and is taken up to the last "from".
var sshdAuth = regexp.MustCompile(`^(Accepted|Failed) \S+ for (?:invalid user (.*)|(\S+)) from (\S+) port \d+(?: ssh2)?(?:: \S+ (\S+).*)?$`)

var keyFingerprint = regexp.MustCompile(`^(SHA256:[A-Za-z0-9+/]{43}|MD5(:[0-9a-f]{2}){16})$`)

type authEventsArgs struct {
	// Since is a Unix time in seconds.
	Since *int64 `json:"since"`
}

func (h *Helper) authEvents(ctx context.Context, raw json.RawMessage) (any, error) {
	var args authEventsArgs
	if decodeStrict(raw, &args) != nil || args.Since == nil {
		return nil, errInvalid
	}
	now := h.Now()
	since := time.Unix(*args.Since, 0)
	if since.After(now) || since.Before(now.Add(-MaxLookback)) {
		return nil, errInvalid
	}
	res := AuthEvents{Events: []AuthEvent{}}
	var err error
	res.Events, err = h.logins(ctx, since, func(AuthEvent) bool { return true }, func() bool {
		res.Truncated = true
		return false
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// Logins reads the logins since a time that keep takes, with the session of each successful one, for a part of qhost that
// runs as root itself and judges a login like the watch does. keep sees every login; more than maxEvents taken is an error.
func (h *Helper) Logins(ctx context.Context, since time.Time, keep func(AuthEvent) bool) ([]AuthEvent, error) {
	full := false
	events, err := h.logins(ctx, since, keep, func() bool { full = true; return false })
	if err == nil && full {
		err = errors.New("too many logins match")
	}
	return events, err
}

// logins collects what keep takes. full is asked for each one beyond maxEvents and ends the read with false.
func (h *Helper) logins(ctx context.Context, since time.Time, keep func(AuthEvent) bool, full func() bool) ([]AuthEvent, error) {
	events := []AuthEvent{}
	isRoot := h.rootCheck()
	var pids []int // of the sshd process that wrote each event
	err := h.Journal(ctx, since, func(line []byte) bool {
		ev, pid, ok := parseAuthEntry(line, isRoot)
		if !ok || !keep(ev) {
			return true
		}
		if len(events) == maxEvents {
			return full()
		}
		events, pids = append(events, ev), append(pids, pid)
		return true
	})
	if err != nil {
		return nil, err
	}
	h.addSessions(ctx, events, pids)
	return events, nil
}

// rootCheck reports whether a user name belongs to root or another account with UID 0, by passwd.
func (h *Helper) rootCheck() func(string) bool {
	seen := map[string]bool{}
	return func(name string) bool {
		if r, ok := seen[name]; ok {
			return r
		}
		acc, err := h.Host.Account(name)
		r := name == "root" || (err == nil && acc.UID == 0)
		seen[name] = r
		return r
	}
}

type journalEntry struct {
	Message  json.RawMessage `json:"MESSAGE"`
	Realtime string          `json:"__REALTIME_TIMESTAMP"`
	// PID is set by journald, never by the process.
	PID string `json:"_PID"`
}

// parseAuthEntry turns one JSON line of journalctl into an event and the process that wrote it, 0 when it is unknown; ok
// is false for any other entry.
func parseAuthEntry(line []byte, isRoot func(string) bool) (ev AuthEvent, pid int, ok bool) {
	var e journalEntry
	if json.Unmarshal(line, &e) != nil {
		return AuthEvent{}, 0, false
	}
	micros, err := strconv.ParseInt(e.Realtime, 10, 64)
	msg, ok := messageText(e.Message)
	if err != nil || !ok {
		return AuthEvent{}, 0, false
	}
	m := sshdAuth.FindStringSubmatch(msg)
	if m == nil {
		return AuthEvent{}, 0, false
	}
	ev = AuthEvent{Time: time.UnixMicro(micros).UTC(), User: clean(m[2]), From: clean(m[4]), Success: m[1] == "Accepted"}
	if m[3] != "" {
		ev.User = clean(m[3])
		ev.Root = isRoot(m[3])
	}
	if keyFingerprint.MatchString(m[5]) {
		ev.Fingerprint = m[5]
	}
	pid, _ = strconv.Atoi(e.PID)
	return ev, pid, true
}

// messageText reads MESSAGE, which journalctl writes as a string, or as an array of bytes when it is not
// valid UTF-8.
func messageText(raw json.RawMessage) (string, bool) {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s, true
	}
	var nums []int
	if json.Unmarshal(raw, &nums) != nil {
		return "", false
	}
	b := make([]byte, 0, len(nums))
	for _, n := range nums {
		if n < 0 || n > 255 {
			return "", false
		}
		b = append(b, byte(n))
	}
	return string(b), true
}

// clean masks what a terminal would act on and cuts a field that comes from a client to maxFieldBytes.
func clean(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return '?'
	}, strings.ToValidUTF8(s, "?"))
	for len(s) > maxFieldBytes {
		_, size := utf8.DecodeLastRuneInString(s)
		s = s[:len(s)-size]
	}
	return s
}
