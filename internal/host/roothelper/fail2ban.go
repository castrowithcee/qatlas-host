package roothelper

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/netip"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Ban is one address that fail2ban blocks. It holds these fields only, never a line of fail2ban-client.
type Ban struct {
	Jail    string    `json:"jail"`
	Address string    `json:"address"`
	Since   time.Time `json:"since"`
	// Until is the end of the ban; nil for a ban without an end.
	Until *time.Time `json:"until,omitempty"`
}

// Fail2banBans states for Fail2banBans.State.
const (
	Fail2banOK           = "ok"
	Fail2banNotInstalled = "not-installed"
	Fail2banNotRunning   = "not-running"
)

// Fail2banBans is the result of fail2ban-bans. Bans is empty unless State is Fail2banOK.
type Fail2banBans struct {
	State string `json:"state"`
	Bans  []Ban  `json:"bans"`
	// Skipped counts the jails and lines that could not be read and are left out.
	Skipped int `json:"skipped"`
	// Truncated says that the list ends early and is not complete.
	Truncated bool `json:"truncated"`
}

const (
	maxJails   = 100
	maxBans    = 5000
	maxF2bOut  = 1 << 20
	f2bTimeFmt = "2006-01-02 15:04:05"
)

var (
	errFail2banMissing = errors.New("fail2ban-client not found")
	errFail2banDown    = errors.New("fail2ban-client failed")
	// jailName is narrow on purpose: the name becomes an argument, so it never starts with a dash.
	jailName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$`)
)

// Fail2banClient runs fail2ban-client with fixed arguments and returns its standard output. It returns
// errFail2banMissing when the program is not installed and errFail2banDown when it fails.
type Fail2banClient func(ctx context.Context, args ...string) (string, error)

var fail2banPaths = []string{"/usr/bin/fail2ban-client", "/bin/fail2ban-client"}

// ReadFail2ban is the Fail2banClient of the host, run without a shell.
func ReadFail2ban(ctx context.Context, args ...string) (string, error) {
	path := ""
	for _, p := range fail2banPaths {
		if info, err := os.Stat(p); err == nil && info.Mode().IsRegular() {
			path = p
			break
		}
	}
	if path == "" {
		return "", errFail2banMissing
	}
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Env = []string{"LC_ALL=C"}
	var out bytes.Buffer
	cmd.Stdout = &limitedWriter{w: &out, left: maxF2bOut}
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", errFail2banDown
	}
	return out.String(), nil
}

// limitedWriter keeps the first left bytes and drops the rest.
type limitedWriter struct {
	w    io.Writer
	left int
}

func (l *limitedWriter) Write(p []byte) (int, error) {
	n := len(p)
	if len(p) > l.left {
		p = p[:l.left]
	}
	l.left -= len(p)
	_, err := l.w.Write(p)
	return n, err
}

func (h *Helper) fail2banBans(ctx context.Context, raw json.RawMessage) (any, error) {
	if len(raw) > 0 && decodeStrict(raw, &struct{}{}) != nil {
		return nil, errInvalid
	}
	if h.Fail2ban == nil {
		return nil, errors.New("no way to run fail2ban-client")
	}
	res := Fail2banBans{State: Fail2banOK, Bans: []Ban{}}
	out, err := h.Fail2ban(ctx, "status")
	switch {
	case errors.Is(err, errFail2banMissing):
		res.State = Fail2banNotInstalled
		return res, nil
	case ctx.Err() != nil:
		return nil, ctx.Err()
	case err != nil:
		// The socket is open to root only, so a failure here is a service that does not run.
		res.State = Fail2banNotRunning
		return res, nil
	}
	jails, skipped := parseJails(out)
	res.Skipped = skipped
	for _, jail := range jails {
		out, err := h.Fail2ban(ctx, "get", jail, "banip", "--with-time")
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil {
			res.Skipped++
			continue
		}
		if !addBans(&res, jail, out) {
			break
		}
	}
	return res, nil
}

// parseJails reads the "Jail list:" line of "fail2ban-client status"; skipped counts names that are refused.
func parseJails(out string) (jails []string, skipped int) {
	for _, line := range strings.Split(out, "\n") {
		_, list, ok := strings.Cut(line, "Jail list:")
		if !ok {
			continue
		}
		for _, name := range strings.Split(list, ",") {
			switch name = strings.TrimSpace(name); {
			case name == "":
			case !jailName.MatchString(name) || len(jails) == maxJails:
				skipped++
			default:
				jails = append(jails, name)
			}
		}
		break
	}
	return jails, skipped
}

// addBans adds the lines of "get <jail> banip --with-time", each "<address> \t<start> + <seconds> = <end>", and
// reports false once the list is full.
func addBans(res *Fail2banBans, jail, out string) bool {
	sc := bufio.NewScanner(strings.NewReader(out))
	sc.Buffer(make([]byte, 0, 4096), 4096)
	for sc.Scan() {
		if strings.TrimSpace(sc.Text()) == "" {
			continue
		}
		b, ok := parseBan(jail, sc.Text())
		switch {
		case !ok:
			res.Skipped++
		case len(res.Bans) == maxBans:
			res.Truncated = true
			return false
		default:
			res.Bans = append(res.Bans, b)
		}
	}
	if sc.Err() != nil {
		res.Skipped++
	}
	return true
}

func parseBan(jail, line string) (Ban, bool) {
	f := strings.Fields(line)
	if len(f) != 8 || f[3] != "+" || f[5] != "=" {
		return Ban{}, false
	}
	addr, err := netip.ParseAddr(f[0])
	if err != nil {
		return Ban{}, false
	}
	since, err := localTime(f[1], f[2])
	if err != nil {
		return Ban{}, false
	}
	secs, err := strconv.ParseInt(f[4], 10, 64)
	if err != nil {
		return Ban{}, false
	}
	b := Ban{Jail: jail, Address: addr.String(), Since: since}
	// A ban without an end counts -1 seconds and ends in the year 9999.
	if secs >= 0 {
		until, err := localTime(f[6], f[7])
		if err != nil {
			return Ban{}, false
		}
		b.Until = &until
	}
	return b, true
}

// localTime reads a time fail2ban writes in the local time of the host, without a zone.
func localTime(date, clock string) (time.Time, error) {
	t, err := time.ParseInLocation(f2bTimeFmt, date+" "+clock, time.Local)
	return t.UTC(), err
}
