package hostfirewall

import (
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// ufw keeps the comment of a rule in its rule files, in the line of the rule. Only root reads them.
var userRuleFiles = []string{"etc/ufw/user.rules", "etc/ufw/user6.rules"}

// UFWRule is one incoming rule of ufw that lets traffic in for a port or a range of ports, with the comment of the
// rule, which qhost uses as the reason the port is open. Protocol is tcp, udp or empty for both.
type UFWRule struct {
	Protocol string
	Low      int
	High     int
	Reason   string
	// Everyone says that the rule holds for every sender and every network interface, which is what
	// "ufw delete allow <port>/<protocol>" removes.
	Everyone bool
}

// ReadUFWRules reads the allow rules of ufw with their comments from the rule files, both address families. A
// rule of both families appears once. The files need root: without it the error says so.
func ReadUFWRules(fsys fs.FS) ([]UFWRule, error) {
	var out []UFWRule
	seen := map[UFWRule]bool{}
	for i, name := range userRuleFiles {
		data, err := fs.ReadFile(fsys, name)
		if err != nil {
			if i > 0 && errors.Is(err, fs.ErrNotExist) {
				continue // a host without IPv6 has no second file
			}
			return nil, fmt.Errorf("read /%s: %w", name, err)
		}
		for _, line := range strings.Split(string(data), "\n") {
			if r, ok := parseUserRule(line); ok && !seen[r] {
				seen[r] = true
				out = append(out, r)
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Low != b.Low {
			return a.Low < b.Low
		}
		return a.Protocol < b.Protocol
	})
	return out, nil
}

// parseUserRule reads a line like
//
//	### tuple ### allow tcp 8080 0.0.0.0/0 any 0.0.0.0/0 in comment=64656d6f
//
// the comment being the hexadecimal form of its text. Rules for outgoing traffic, of other actions, for an
// application profile or with a source port are skipped.
func parseUserRule(line string) (UFWRule, bool) {
	rest, ok := strings.CutPrefix(strings.TrimSpace(line), "### tuple ### ")
	if !ok {
		return UFWRule{}, false
	}
	rest, comment, _ := strings.Cut(rest, " comment=")
	f := strings.Fields(rest)
	// action proto dport dst sport src direction
	if len(f) < 7 || (f[0] != "allow" && f[0] != "limit") || f[4] != "any" || !strings.HasPrefix(f[6], "in") {
		return UFWRule{}, false
	}
	lo, hi, good := parsePortSpec(f[2])
	if !good || (f[1] != "any" && f[1] != "tcp" && f[1] != "udp") {
		return UFWRule{}, false
	}
	r := UFWRule{Protocol: f[1], Low: lo, High: hi, Everyone: anySource(f[5]) && anySource(f[3]) && f[6] == "in", Reason: decodeComment(comment)}
	if r.Protocol == "any" {
		r.Protocol = ""
	}
	return r, true
}

// decodeComment reads the hexadecimal form of a comment; a comment that is not valid text counts as none.
func decodeComment(s string) string {
	b, err := hex.DecodeString(strings.TrimSpace(s))
	if err != nil || !utf8.Valid(b) {
		return ""
	}
	return string(b)
}

func parsePortSpec(s string) (lo, hi int, ok bool) {
	a, b, isRange := strings.Cut(s, ":")
	lo, err := strconv.Atoi(a)
	if err != nil || lo < 1 || lo > 65535 {
		return 0, 0, false
	}
	if !isRange {
		return lo, lo, true
	}
	hi, err = strconv.Atoi(b)
	return lo, hi, err == nil && hi >= lo && hi <= 65535
}

// ReasonFor is the comment of the first rule with one that covers the port.
func ReasonFor(rules []UFWRule, proto string, port int) string {
	for _, r := range rules {
		if r.Reason != "" && port >= r.Low && port <= r.High && (r.Protocol == "" || r.Protocol == proto) {
			return r.Reason
		}
	}
	return ""
}

func anySource(s string) bool {
	return s == "0.0.0.0/0" || s == "::/0" || s == "anywhere" || s == "Anywhere"
}
