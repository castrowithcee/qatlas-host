package selinux

import (
	"bufio"
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/traefikfilter"
)

// Rule is a permanent file-context rule and the tree it labels.
type Rule struct {
	// Pattern is the regular expression of the rule as semanage takes it; it matches the whole path.
	Pattern string
	// Path is the tree the rule labels; it need not exist yet.
	Path string
	// Type is the SELinux type of every entry of the tree.
	Type string
	// Need says in plain words who needs the label, for the findings of the doctor.
	Need string
	// Depth bounds the check of the tree: entries deeper below Path than Depth are not read. Zero checks the whole
	// tree. restorecon always relabels the whole tree, and what is made later inherits the type of its folder.
	Depth int
}

// TreeRule is the rule that gives the folder p and everything below it the type typ.
func TreeRule(p, typ, need string) Rule {
	return Rule{Pattern: regexp.QuoteMeta(p) + "(/.*)?", Path: p, Type: typ, Need: need}
}

// PathRules are the rules for the paths of qhost itself. The services run unconfined (unconfined_service_t),
// because systemd starts the program with its default type bin_t, and the administrator runs it unconfined too, so
// the default types of every other path serve them. The exceptions are confined readers: the reverse proxy
// (ProxyRules) and sshd, which reads the key files of the accounts of
// the control stations, whose homes lie in /var/lib, and the policy lets it read keys only under the type of an SSH
// folder in a home, as the policy itself sets for other accounts with a home in /var/lib.
var PathRules = append(stationRules(), ProxyRules...)

// ProxyRules are the rule for the folder of the socket through which the reverse proxy reads the labels of the
// stacks: its container is confined and may use the folder and the socket made in it only under container_file_t.
var ProxyRules = []Rule{TreeRule(traefikfilter.Dir, containerType, "the reverse proxy reads the containers over the socket there")}

func stationRules() []Rule {
	var out []Rule
	for _, a := range control.StationAccounts() {
		out = append(out, TreeRule(path.Dir(a.KeysFile()), "ssh_home_t", "sshd reads the keys of the control stations there"))
	}
	return out
}

// StackFolderDepth is how deep the check of a stack folder reads: the folder, its stacks and their entries, such as
// the data folders, so that a large data folder is never read whole.
const StackFolderDepth = 3

// StackFolderRule is the rule for a stack folder whose subfolders containers bind. A container that SELinux confines
// (container_t), as the engine runs it where its SELinux support is on, may use only files of the type
// container_file_t. The rule gives the folder that type without a category, as the option z of a bind mount does;
// a file that the option Z gave a private category keeps it, because restorecon leaves a customizable type alone.
func StackFolderRule(dir string) Rule {
	r := TreeRule(dir, containerType, "containers use the folders they bind from it")
	r.Depth = StackFolderDepth
	return r
}

// Label is an entry of a tree with the type it carries; empty means it has no label.
type Label struct{ Path, Type string }

// Problem is a rule the host does not have, or whose tree carries other types.
type Problem struct {
	Rule Rule
	// RuleType is the type of the local rule with the pattern of Rule; empty means there is none.
	RuleType string
	// Wrong are the entries of the tree whose type is not the one of Rule, in the order of the tree.
	Wrong []Label
}

// RuleMissing reports whether semanage has to add or change the rule.
func (p Problem) RuleMissing() bool { return p.RuleType != p.Rule.Type }

// Check returns the mode of SELinux and, where it is active, the rules the host lacks or whose trees carry other
// labels, in the order of rules. Where SELinux is not active it reads nothing more.
func (h Host) Check(rules []Rule) (Mode, []Problem, error) {
	mode, err := h.Mode()
	if err != nil || !mode.Active() {
		return mode, nil, err
	}
	local, err := h.localTypes()
	if err != nil {
		return mode, nil, err
	}
	var out []Problem
	for _, r := range rules {
		r = h.canonical(r)
		wrong, err := h.wrongLabels(r)
		if err != nil {
			return mode, nil, err
		}
		if p := (Problem{Rule: r, RuleType: local[r.Pattern], Wrong: wrong}); p.RuleMissing() || len(wrong) > 0 {
			out = append(out, p)
		}
	}
	return mode, out, nil
}

// canonical returns r with its pattern written as semanage takes it: where the policy treats a folder as another
// one, as /run as /var/run on RHEL 9 and the other way round on RHEL 10, only the other one may stand in a rule.
// The tree stays at Path, where restorecon and the labels are read the same way.
func (h Host) canonical(r Rule) Rule {
	policy, err := h.policy()
	if err != nil {
		return r
	}
	data, err := os.ReadFile(h.path("/etc/selinux/" + policy + "/contexts/files/file_contexts.subs_dist"))
	if err != nil {
		return r
	}
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) != 2 || strings.HasPrefix(f[0], "#") {
			continue
		}
		rest, ok := strings.CutPrefix(r.Path, f[0])
		if !ok || rest != "" && rest[0] != '/' {
			continue
		}
		if tail, ok := strings.CutPrefix(r.Pattern, regexp.QuoteMeta(r.Path)); ok {
			r.Pattern = regexp.QuoteMeta(f[1]+rest) + tail
		}
		return r
	}
	return r
}

// PlanDrop returns the commands that take away those of the rules the host has, where SELinux is active.
func (h Host) PlanDrop(rules []Rule) (Plan, error) {
	mode, err := h.Mode()
	if err != nil || !mode.Active() {
		return Plan{}, err
	}
	local, err := h.localTypes()
	if err != nil {
		return Plan{}, err
	}
	var plan Plan
	for _, r := range rules {
		if local[h.canonical(r).Pattern] != "" {
			plan = plan.Then(h.Drop(r))
		}
	}
	return plan, nil
}

// wrongLabels walks the tree of the rule without following links; a tree that does not exist has none.
func (h Host) wrongLabels(r Rule) ([]Label, error) {
	var out []Label
	top := h.path(r.Path)
	err := filepath.WalkDir(top, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if d == nil && errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		got, err := h.label(p)
		if err != nil {
			return err
		}
		if t := contextType(got); t != r.Type {
			out = append(out, Label{Path: h.hostPath(p), Type: t})
		}
		if d.IsDir() && r.Depth > 0 && depth(top, p) >= r.Depth {
			return fs.SkipDir
		}
		return nil
	})
	return out, err
}

// depth is the number of levels p lies below top.
func depth(top, p string) int {
	rel, err := filepath.Rel(top, p)
	if err != nil || rel == "." {
		return 0
	}
	return strings.Count(rel, string(filepath.Separator)) + 1
}
