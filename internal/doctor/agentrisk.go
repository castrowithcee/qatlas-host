package doctor

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	kit "github.com/castrowithcee/qatlas-kit/doctor"

	"github.com/castrowithcee/qatlas-host/internal/admins"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
)

const areaAccess = "access"

// sudoTimeout bounds one query of the rules of an account.
const sudoTimeout = 5 * time.Second

const riskNextStep = "Give agents an account of their own, without sudo and only in the group " + control.ServiceGroup +
	", and keep sudo with a password for people. qhost changes neither sudoers nor groups."

func registerAgentRisk(reg *kit.Registry, env Env) error {
	return register(reg, kit.Check{ID: "agent-risk", Title: "agent risk of the administrator accounts", Area: areaAccess,
		Timeout: time.Minute, Run: env.checkAgentRisk})
}

// checkAgentRisk warns for each administrator account (member of qhost and of the admin group) that may use sudo without a
// password for every command or is in the group docker: an agent that runs under it needs no person to say yes.
// As root it asks sudo about each account; without root only about the own account, since sudo shows the rules of
// others to root only. The group membership needs no root.
func (e Env) checkAgentRisk(ctx context.Context) ([]kit.Finding, error) {
	groups, err := e.accountsOf(control.ServiceGroup, admins.AdminGroup, deploysetup.DockerGroup)
	if errors.Is(err, fs.ErrNotExist) {
		return []kit.Finding{{Severity: kit.SeverityUnchecked, Subject: "administrator accounts", Reason: "the group database cannot be read"}}, nil
	} else if err != nil {
		return nil, err
	}
	if groups[admins.AdminGroup] == nil {
		return []kit.Finding{{Severity: kit.SeverityUnchecked, Subject: "administrator accounts",
			Reason: "the host has no group " + admins.AdminGroup + ", so it has no administrator accounts to look at"}}, nil
	}
	self := e.currentUser()
	slugs := slugger{}
	timestamp := slugs.of("timestamp") // reserved for the hint below
	var out []kit.Finding
	withSudo := false
	for _, name := range groups[admins.AdminGroup] {
		if !slices.Contains(groups[control.ServiceGroup], name) {
			continue
		}
		f, shown, hasSudo := e.accountFinding(ctx, name, slices.Contains(groups[deploysetup.DockerGroup], name), self)
		withSudo = withSudo || hasSudo
		if shown {
			f.ID = "agent-risk." + slugs.of(name)
			out = append(out, f)
		}
	}
	if withSudo {
		out = append(out, kit.Finding{ID: "agent-risk." + timestamp, Severity: kit.SeverityInfo, Subject: "sudo time stamp",
			Cause:    "an agent in the same terminal as a person can use the sudo time stamp that the password of the person opened",
			NextStep: "Run agents in a terminal of their own, or end the time stamp with 'sudo -k' before an agent starts."})
	}
	return out, nil
}

// accountFinding judges one administrator account. shown is false when there is nothing to say; hasSudo tells that
// the account has sudo rules that all need a password.
func (e Env) accountFinding(ctx context.Context, name string, docker bool, self string) (f kit.Finding, shown, hasSudo bool) {
	f = kit.Finding{Severity: kit.SeverityWarning, Subject: "account " + name, NextStep: riskNextStep}
	var causes []string
	if docker {
		causes = append(causes, "it is in the group "+deploysetup.DockerGroup+", which gives it the rights of root at the engine")
	}
	rules, err := e.sudoRules(ctx, name, self)
	if err == nil && rules.full {
		causes = append(causes, "it may run every command as root with sudo without a password")
	}
	hasSudo = err == nil && !rules.full && rules.any
	switch {
	case len(causes) > 0:
		f.Cause = strings.Join(causes, ", and ")
		if err != nil {
			f.Cause += " (its sudo rules are not checked: " + err.Error() + ")"
		}
	case err != nil:
		f.Severity, f.NextStep, f.Reason = kit.SeverityUnchecked, "", err.Error()
	case len(rules.restricted) > 0:
		f.Severity, f.Cause = kit.SeverityInfo, "sudo needs no password for: "+strings.Join(rules.restricted, "; ")
	default:
		return f, false, hasSudo
	}
	return f, true, hasSudo
}

func (e Env) currentUser() string {
	if e.CurrentUser != nil {
		return e.CurrentUser()
	}
	if u, err := user.Current(); err == nil {
		return u.Username
	}
	return ""
}

// accountsOf returns the accounts of each named group that exists, per the group and passwd files below the root:
// members of the group and users with it as primary group. A group that does not exist has no entry; the first
// entry of a name decides, as getgrnam does.
func (e Env) accountsOf(names ...string) (map[string][]string, error) {
	groupData, err := os.ReadFile(filepath.Join(e.Root, admins.DefaultGroupFile))
	if err != nil {
		return nil, err
	}
	passwd, err := os.ReadFile(filepath.Join(e.Root, admins.DefaultPasswdFile))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	out, gids := groupMembers(string(groupData), names)
	for _, line := range strings.Split(string(passwd), "\n") {
		f := strings.Split(line, ":")
		if len(f) < 4 || f[0] == "" {
			continue
		}
		for g, gid := range gids {
			if gid != "" && f[3] == gid && !slices.Contains(out[g], f[0]) {
				out[g] = append(out[g], f[0])
			}
		}
	}
	return out, nil
}

// groupMembers reads the listed members of the named groups and their group numbers from the group file.
func groupMembers(data string, names []string) (members map[string][]string, gids map[string]string) {
	members, gids = map[string][]string{}, map[string]string{}
	for _, line := range strings.Split(data, "\n") {
		f := strings.Split(line, ":")
		if len(f) < 4 || !slices.Contains(names, f[0]) || members[f[0]] != nil {
			continue
		}
		gids[f[0]] = f[2]
		members[f[0]] = []string{}
		for _, m := range strings.Split(f[3], ",") {
			if m != "" && !slices.Contains(members[f[0]], m) {
				members[f[0]] = append(members[f[0]], m)
			}
		}
	}
	return members, gids
}

// sudoRules asks sudo, never for a password, what the account may do. The name comes from the group file, so it is
// one argument, never part of a shell line, and one that could read as an option is refused.
func (e Env) sudoRules(ctx context.Context, name, self string) (sudoResult, error) {
	args := []string{"-n", "-l"}
	if e.IsRoot != nil && e.IsRoot() {
		if name == "" || strings.HasPrefix(name, "-") {
			return sudoResult{}, errors.New("the account name is not safe to pass to sudo")
		}
		args = append(args, "-U", name)
	} else if name != self {
		return sudoResult{}, errors.New(NoRootReason)
	}
	ctx, cancel := context.WithTimeout(ctx, sudoTimeout)
	defer cancel()
	run := e.Sudo
	if run == nil {
		run = runSudo
	}
	out, err := run(ctx, args...)
	text := string(out)
	// The second text is the one of sudo-rs.
	if err != nil && (strings.Contains(text, "a password is required") || strings.Contains(text, "interactive authentication is required")) {
		return sudoResult{}, errSudoPassword
	}
	if err != nil && !strings.Contains(text, "not allowed to run sudo") && !strings.Contains(text, "may not run sudo") {
		return sudoResult{}, fmt.Errorf("sudo could not tell the rules: %w", err)
	}
	return parseSudo(text), nil
}

// errSudoPassword: sudo tells its rules without a password only to an account that has a rule without one.
var errSudoPassword = errors.New("sudo could not tell the rules: it asks for a password")

// runSudo runs sudo with the input closed, so that even without -n it could not wait for a password, and in English,
// because its output is read here.
func runSudo(ctx context.Context, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "sudo", args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	return cmd.CombinedOutput()
}

type sudoResult struct {
	// full: every command as root without a password. any: at least one rule. restricted: the other rules without a
	// password.
	full, any  bool
	restricted []string
}

var sudoTag = regexp.MustCompile(`^([A-Z_]+):\s*`)

// parseSudo reads the output of 'sudo -l'. A rule line is "(runas) [TAG:] command, [TAG:] command, ...". Without
// a PASSWD tag a rule needs no password only when the defaults carry !authenticate. shortcut: a comma inside a
// command is not told apart from a separator, when sudoers escapes it, which 'sudo -l' prints as '\,'.
func parseSudo(text string) sudoResult {
	var res sudoResult
	lines := strings.Split(text, "\n")
	noAuth := false
	for _, l := range lines {
		if t := strings.TrimSpace(l); !strings.HasPrefix(t, "(") {
			noAuth = noAuth || slices.Contains(splitTrim(t), "!authenticate")
		}
	}
	for _, l := range lines {
		if s := strings.TrimSpace(l); strings.HasPrefix(s, "(") {
			res.any = true
			res.addRule(s, noAuth)
		}
	}
	return res
}

func splitTrim(s string) []string {
	parts := strings.Split(s, ",")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

// addRule sorts the commands of one rule line into full and restricted; nopass is the state before the first tag.
func (res *sudoResult) addRule(s string, nopass bool) {
	runas := ""
	for ; s != ""; s = strings.TrimSpace(s) {
		if strings.HasPrefix(s, "(") {
			end := strings.IndexByte(s, ')')
			if end < 0 {
				return
			}
			runas, s = s[1:end], s[end+1:]
			continue
		}
		var cmd string
		nopass, s = readTags(s, nopass)
		cmd, s, _ = strings.Cut(s, ",")
		if cmd = strings.TrimSpace(cmd); cmd == "" || !nopass {
			continue
		}
		if cmd == "ALL" && runsAsRoot(runas) {
			res.full = true
		} else {
			res.restricted = append(res.restricted, "("+runas+") "+cmd)
		}
	}
}

// readTags strips the tags in front of a command and returns the password state they leave.
func readTags(s string, nopass bool) (bool, string) {
	for m := sudoTag.FindStringSubmatch(s); m != nil; m = sudoTag.FindStringSubmatch(s) {
		switch m[1] {
		case "NOPASSWD":
			nopass = true
		case "PASSWD":
			nopass = false
		}
		s = s[len(m[0]):]
	}
	return nopass, s
}

// runsAsRoot reports whether a runas list such as "ALL : ALL" or "root, operator" includes root.
func runsAsRoot(runas string) bool {
	user, _, _ := strings.Cut(runas, ":")
	for _, u := range strings.Split(user, ",") {
		if u = strings.TrimSpace(u); u == "ALL" || u == "root" {
			return true
		}
	}
	return false
}
