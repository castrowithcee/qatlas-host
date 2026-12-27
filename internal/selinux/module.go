package selinux

import (
	"bytes"
	"compress/bzip2"
	"context"
	_ "embed"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

//go:embed qhost.cil
var qhostCIL []byte

// Module is a policy module in CIL.
type Module struct {
	Name string
	CIL  []byte
}

// QhostModule is the policy module of qhost: it grants what the standard types do not allow, the move of a service
// with NoNewPrivileges into the docker client and the connection of the reverse proxy to the deploy service
// (qhost.cil).
var QhostModule = Module{Name: "qhost", CIL: qhostCIL}

// modulePriority is the priority semodule gives a module it installs without --priority.
const modulePriority = "400"

// maxModule bounds the stored module that is read back.
const maxModule = 1 << 20

// CheckModule returns the mode of SELinux and whether the module is installed as m holds it. Where SELinux is not
// active the module counts as installed and nothing more is read. The store of the policy is readable by root only.
func (h Host) CheckModule(m Module) (Mode, bool, error) {
	mode, err := h.Mode()
	if err != nil || !mode.Active() {
		return mode, true, err
	}
	stored, err := h.storedModule(m)
	if err != nil {
		return mode, false, err
	}
	return mode, stored != nil && normalCIL(stored) == normalCIL(m.CIL), nil
}

// storedModule reads the module from the store of the policy: the source semodule took, else the CIL it made of it,
// each maybe compressed with bzip2. nil means the module is not installed.
func (h Host) storedModule(m Module) ([]byte, error) {
	policy, err := h.policy()
	if err != nil {
		return nil, err
	}
	dir := h.path("/var/lib/selinux/" + policy + "/active/modules/" + modulePriority + "/" + m.Name)
	for _, name := range []string{"hll", "cil"} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		} else if err != nil {
			return nil, err
		}
		if bytes.HasPrefix(data, []byte("BZh")) {
			if data, err = io.ReadAll(io.LimitReader(bzip2.NewReader(bytes.NewReader(data)), maxModule)); err != nil {
				return nil, err
			}
		}
		return data, nil
	}
	return nil, nil
}

var (
	cilComment = regexp.MustCompile(`;[^\n]*`)
	cilSpace   = regexp.MustCompile(`\s+`)
)

// normalCIL drops the comments and the layout of a module, which the store need not keep.
func normalCIL(b []byte) string {
	s := cilComment.ReplaceAllString(string(b), "")
	s = cilSpace.ReplaceAllString(s, " ")
	return strings.TrimSpace(strings.NewReplacer("( ", "(", " )", ")").Replace(s))
}

// ModulePlan returns the step that installs the module with semodule from a copy in a new temporary folder, which
// is removed afterwards. Installing it again replaces it.
func (h Host) ModulePlan(m Module) Plan {
	return Plan{steps: []step{{
		display: "semodule --install " + m.Name + ".cil (the policy module of this release, copied to a new temporary folder)",
		run: func(ctx context.Context) error {
			dir, err := os.MkdirTemp("", "qhost-selinux-")
			if err != nil {
				return err
			}
			defer func() { _ = os.RemoveAll(dir) }()
			file := filepath.Join(dir, m.Name+".cil")
			if err := os.WriteFile(file, m.CIL, 0o600); err != nil {
				return err
			}
			return h.command("semodule", "--install", file).run(ctx)
		},
	}}}
}

// PlanRemoveModule returns the plan that removes m where SELinux is active and m is installed; else nothing.
func (h Host) PlanRemoveModule(m Module) (Plan, error) {
	mode, err := h.Mode()
	if err != nil || !mode.Active() {
		return Plan{}, err
	}
	stored, err := h.storedModule(m)
	if err != nil || stored == nil {
		return Plan{}, err
	}
	return Plan{steps: []step{h.command("semodule", "--remove", m.Name)}}, nil
}

// PlanModule returns the plan that installs m where SELinux is active and m is not installed as it is; else nothing.
func (h Host) PlanModule(m Module) (Plan, error) {
	_, current, err := h.CheckModule(m)
	if err != nil || current {
		return Plan{}, err
	}
	return h.ModulePlan(m), nil
}
