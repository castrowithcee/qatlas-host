package hostfirewall

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// The firewall for containers is a block of qhost in the files of ufw that run after its own rules, one per address
// family. It fills the chain DOCKER-USER, the one place where rules apply to the ports Docker publishes, so that a new
// connection reaches a published port only when ufw allows that port. ufw loads it with every start and reload, and
// Docker keeps the chain when it starts. Everything outside the block stays as it is.
const (
	ContainerBlockBegin = "# BEGIN qhost firewall for containers"
	ContainerBlockEnd   = "# END qhost firewall for containers"
	// DockerPortReason is the reason of the ufw rule that opens a port Docker published when the firewall for
	// containers was turned on.
	DockerPortReason = "published by Docker"
	// containerComment marks the rules of the block in the chain, so that they can be told apart there.
	containerComment = "qhost"
)

// AfterRules are the files that hold the block, for IPv4 and IPv6.
var AfterRules = []string{"/etc/ufw/after.rules", "/etc/ufw/after6.rules"}

// PortSpan is a port or a range of ports of one protocol.
type PortSpan struct {
	Protocol string
	Low      int
	High     int
}

func (s PortSpan) spec() string {
	if s.Low == s.High {
		return strconv.Itoa(s.Low)
	}
	return strconv.Itoa(s.Low) + ":" + strconv.Itoa(s.High)
}

// allowedSpans are the ports ufw opens for everyone, a rule for both protocols counted for each.
func allowedSpans(rules []UFWRule) []PortSpan {
	var out []PortSpan
	for _, r := range rules {
		if !r.Everyone {
			continue
		}
		protos := []string{r.Protocol}
		if r.Protocol == "" {
			protos = []string{"tcp", "udp"}
		}
		for _, p := range protos {
			if s := (PortSpan{p, r.Low, r.High}); !slices.Contains(out, s) {
				out = append(out, s)
			}
		}
	}
	slices.SortStableFunc(out, func(a, b PortSpan) int {
		if a.Low != b.Low {
			return a.Low - b.Low
		}
		return strings.Compare(a.Protocol, b.Protocol)
	})
	return out
}

// ContainerBlock is the block for the rules of ufw, the same for both address families. Established connections and
// all traffic Docker did not redirect to a published port, such as what the containers send out or to each other,
// pass on to the rules of Docker. A new connection to a published port passes only when ufw allows its port as the
// sender addressed it (--ctorigdstport); otherwise it is dropped.
func ContainerBlock(rules []UFWRule) string {
	var b strings.Builder
	b.WriteString(ContainerBlockBegin + "\n" +
		"# Written by qhost from the rules of ufw and written again after every change of a port; do not edit.\n" +
		"*filter\n:DOCKER-USER - [0:0]\n")
	rule := func(match, target string) {
		fmt.Fprintf(&b, "-A DOCKER-USER %s -m comment --comment %s -j %s\n", match, containerComment, target)
	}
	rule("-m conntrack --ctstate RELATED,ESTABLISHED", "RETURN")
	for _, s := range allowedSpans(rules) {
		rule("-p "+s.Protocol+" -m conntrack --ctstate DNAT --ctorigdstport "+s.spec(), "RETURN")
	}
	for _, p := range []string{"tcp", "udp"} {
		rule("-p "+p+" -m conntrack --ctstate DNAT", "DROP")
	}
	b.WriteString("COMMIT\n" + ContainerBlockEnd + "\n")
	return b.String()
}

// ErrDamagedBlock marks a file whose block of qhost has lost a marker or holds it twice.
var ErrDamagedBlock = errors.New("the block of qhost for containers is damaged: a BEGIN or END line is missing or repeated")

// blockLines finds the lines of the markers; -1, -1 when the file has no block.
func blockLines(lines []string) (int, int, error) {
	begin, end := -1, -1
	for i, l := range lines {
		switch strings.TrimSpace(l) {
		case ContainerBlockBegin:
			if begin >= 0 {
				return 0, 0, ErrDamagedBlock
			}
			begin = i
		case ContainerBlockEnd:
			if end >= 0 {
				return 0, 0, ErrDamagedBlock
			}
			end = i
		}
	}
	if (begin < 0) != (end < 0) || end < begin {
		return 0, 0, ErrDamagedBlock
	}
	return begin, end, nil
}

// SetContainerBlock returns content with its block replaced by block, or with block added at the end when it has
// none. An empty block removes the block. Nothing outside the block changes.
func SetContainerBlock(content []byte, block string) ([]byte, error) {
	lines := strings.SplitAfter(string(content), "\n")
	begin, end, err := blockLines(lines)
	if err != nil {
		return nil, err
	}
	if begin >= 0 {
		return []byte(strings.Join(lines[:begin], "") + block + strings.Join(lines[end+1:], "")), nil
	}
	if block == "" {
		return content, nil
	}
	out := string(content)
	if out != "" && !strings.HasSuffix(out, "\n") {
		out += "\n"
	}
	return []byte(out + block), nil
}

// HasContainerBlock reports whether content holds the block of qhost; a damaged block counts as one.
func HasContainerBlock(content []byte) bool {
	begin, _, err := blockLines(strings.SplitAfter(string(content), "\n"))
	return err != nil || begin >= 0
}

// OtherDockerUser reports whether content names DOCKER-USER outside the block of qhost, as another tool that filters
// the ports of containers does.
func OtherDockerUser(content []byte) bool {
	rest, err := SetContainerBlock(content, "")
	return err != nil || strings.Contains(string(rest), "DOCKER-USER")
}

// DockerUserChain is what the chain DOCKER-USER holds, read from the output of 'iptables -S DOCKER-USER'.
type DockerUserChain struct {
	// QHost is set when the chain holds the rules of the block of qhost.
	QHost bool
	// Foreign are the rules that are not of qhost and filter, that is all but a RETURN such as Docker puts there.
	Foreign []string
	// Allowed are the ports the block lets a new connection reach.
	Allowed []PortSpan
}

// ParseDockerUser reads the output of 'iptables -S DOCKER-USER' or 'ip6tables -S DOCKER-USER'.
func ParseDockerUser(out string) DockerUserChain {
	var c DockerUserChain
	for _, line := range strings.Split(strings.ReplaceAll(out, "\r", ""), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "-A DOCKER-USER ") {
			continue
		}
		f := strings.Fields(line)
		opt := func(name string) string {
			if i := slices.Index(f, name); i >= 0 && i+1 < len(f) {
				return strings.Trim(f[i+1], `"`)
			}
			return ""
		}
		if opt("--comment") != containerComment {
			// A RETURN filters nothing, whatever it matches.
			if opt("-j") != "RETURN" {
				c.Foreign = append(c.Foreign, line)
			}
			continue
		}
		c.QHost = true
		if port := opt("--ctorigdstport"); port != "" && opt("-j") == "RETURN" {
			if lo, hi, ok := parsePortSpec(port); ok {
				c.Allowed = append(c.Allowed, PortSpan{opt("-p"), lo, hi})
			}
		}
	}
	return c
}

// Allows reports whether the block lets a new connection reach port.
func (c DockerUserChain) Allows(proto string, port int) bool {
	return slices.ContainsFunc(c.Allowed, func(s PortSpan) bool { return s.Protocol == proto && port >= s.Low && port <= s.High })
}
