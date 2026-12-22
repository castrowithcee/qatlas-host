package hostfirewall

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"
)

// UFWTuple is one rule of ufw for incoming connections as its rule files hold it, in the order in which ufw decides.
// Unlike UFWRule it also names rules that block and those of an application profile, whose ports ufw writes out.
type UFWTuple struct {
	// Action is allow, limit, deny or reject.
	Action string
	// Protocol is tcp, udp, another protocol or empty for all.
	Protocol string
	// Ports are the ports of the rule, none for all; Protocol is not set in them. Unread says they cannot be read.
	Ports  []Allow
	Unread bool
	// Everyone says that the rule holds for every sender, every address of the host and every interface.
	Everyone bool
	// Profile says that the rule names an application profile, such as OpenSSH.
	Profile bool
	Comment string
}

// Opens says that the rule lets in, Everyone left aside.
func (t UFWTuple) Opens() bool { return t.Action == "allow" || t.Action == "limit" }

// ParseUFWTuples reads the rules of one rule file of ufw.
func ParseUFWTuples(data []byte) []UFWTuple {
	var out []UFWTuple
	for _, line := range strings.Split(string(data), "\n") {
		if t, ok := parseUFWTuple(line); ok {
			out = append(out, t)
		}
	}
	return out
}

func parseUFWTuple(line string) (UFWTuple, bool) {
	rest, ok := strings.CutPrefix(strings.TrimSpace(line), "### tuple ### ")
	if !ok {
		return UFWTuple{}, false
	}
	rest, comment, _ := strings.Cut(rest, " comment=")
	// action proto dport dst sport src direction, with the two application profiles before the direction if one is used
	f := strings.Fields(rest)
	if len(f) != 7 && len(f) != 9 {
		return UFWTuple{}, false
	}
	direction := f[len(f)-1]
	action, _, _ := strings.Cut(f[0], "_") // allow_log also writes a log
	switch action {
	case "allow", "limit", "deny", "reject":
	default:
		return UFWTuple{}, false // a rule for forwarded traffic
	}
	if !strings.HasPrefix(direction, "in") {
		return UFWTuple{}, false
	}
	t := UFWTuple{Action: action, Protocol: f[1], Comment: decodeComment(comment), Profile: len(f) == 9,
		Everyone: direction == "in" && f[4] == "any" && anySource(f[3]) && anySource(f[5])}
	if t.Protocol == "any" {
		t.Protocol = ""
	}
	if f[2] == "any" {
		return t, true
	}
	for _, p := range strings.Split(f[2], ",") {
		lo, hi, ok := parsePortSpec(p)
		if !ok {
			t.Ports, t.Unread = nil, true
			return t, true
		}
		t.Ports = append(t.Ports, Allow{Low: lo, High: hi})
	}
	return t, true
}

// ReadUFWTuples reads the rules of ufw, those for IPv4 first. The files need root.
func ReadUFWTuples(fsys fs.FS) ([]UFWTuple, error) {
	var out []UFWTuple
	for i, name := range userRuleFiles {
		data, err := fs.ReadFile(fsys, name)
		if i > 0 && errors.Is(err, fs.ErrNotExist) {
			continue // a host without IPv6 has no second file
		}
		if err != nil {
			return nil, fmt.Errorf("read /%s: %w", name, err)
		}
		out = append(out, ParseUFWTuples(data)...)
	}
	return out, nil
}

// Contains says that every port of b is one of a, Overlaps that at least one is; both only for the same protocol.
func (a Allow) Contains(b Allow) bool {
	return a.Protocol == b.Protocol && a.Low <= b.Low && b.High <= a.High
}

func (a Allow) Overlaps(b Allow) bool {
	return a.Protocol == b.Protocol && a.Low <= b.High && b.Low <= a.High
}

// FirewalldSpec is the form firewalld takes: 22/tcp or 6000-6010/udp.
func (a Allow) FirewalldSpec() string { return strings.Replace(a.String(), ":", "-", 1) }

// ParseFirewalldSpec reads the form of FirewalldSpec for tcp and udp.
func ParseFirewalldSpec(s string) (Allow, bool) {
	if strings.Contains(s, ":") {
		return Allow{}, false
	}
	return ParseAllow(strings.Replace(s, "-", ":", 1))
}
