package roothelper

import (
	"context"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// AuthEvent is one finished login attempt over SSH. It holds these fields only, never the log line.
type AuthEvent struct {
	Time time.Time `json:"time"`
	User string    `json:"user"`
	// From is the address of the client as sshd names it.
	From string `json:"from"`
	// Fingerprint is the SHA256 or MD5 fingerprint of the key of a key login; empty for other methods.
	Fingerprint string `json:"fingerprint,omitempty"`
	Success     bool   `json:"success"`
	// Root says the login was for root or another account with UID 0.
	Root bool `json:"root"`
}

// AuthEvents is the result of auth-events, oldest first.
type AuthEvents struct {
	Events []AuthEvent `json:"events"`
	// Truncated says that more events followed; a request from the time of the last event reads on.
	Truncated bool `json:"truncated"`
}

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
	isRoot := h.rootCheck()
	err := h.Journal(ctx, since, func(line []byte) bool {
		ev, ok := parseAuthEntry(line, isRoot)
		if !ok {
			return true
		}
		if len(res.Events) == maxEvents {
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
}

// parseAuthEntry turns one JSON line of journalctl into an event; ok is false for any other entry.
func parseAuthEntry(line []byte, isRoot func(string) bool) (AuthEvent, bool) {
	var e journalEntry
	if json.Unmarshal(line, &e) != nil {
		return AuthEvent{}, false
	}
	micros, err := strconv.ParseInt(e.Realtime, 10, 64)
	msg, ok := messageText(e.Message)
	if err != nil || !ok {
		return AuthEvent{}, false
	}
	m := sshdAuth.FindStringSubmatch(msg)
	if m == nil {
		return AuthEvent{}, false
	}
	ev := AuthEvent{Time: time.UnixMicro(micros).UTC(), User: clean(m[2]), From: clean(m[4]), Success: m[1] == "Accepted"}
	if m[3] != "" {
		ev.User = clean(m[3])
		ev.Root = isRoot(m[3])
	}
	if keyFingerprint.MatchString(m[5]) {
		ev.Fingerprint = m[5]
	}
	return ev, true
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
