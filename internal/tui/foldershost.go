package tui

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// Folders is the host side of binding a stack folder. It acts on the host, not through the service, because the
// service runs sandboxed and never creates a folder itself.
type Folders interface {
	// Missing reports whether the folder does not exist yet.
	Missing(dir string) (bool, error)
	// Grant creates the folder when create is set, which the person confirmed, gives it the SELinux label where
	// SELinux is active and lets the service write to it. A LabelWarning says that only the label is missing.
	Grant(ctx context.Context, dir string, create bool) error
	// SELinuxMode is the mode of SELinux where it is active, enforcing or permissive, and empty where it is not;
	// Grant then labels the folder.
	SELinuxMode() string
	// PlanPermissions works out which permissions the folder needs for the service to write it, from the
	// answer of SourceInspect; it changes nothing. The plan is empty when the service can write already.
	PlanPermissions(ctx context.Context, res control.SourceInspectResult) (PermPlan, error)
	// ApplyPermissions carries out a plan the person confirmed.
	ApplyPermissions(ctx context.Context, plan PermPlan) error
	// ReadOnly reports whether the file system of the folder, or of its nearest existing parent, is read-only;
	// only the host can tell, because the service sees every folder it may not write as read-only.
	ReadOnly(path string) (bool, error)
	// Engines adds to the answer of SourceInspect the containers that run in the stack folders in the rootless
	// engines of other users, and the engines that could not be asked; only the host can read them, and only
	// as root. It only reads and returns res unchanged for a rejection or an answer without stacks.
	Engines(ctx context.Context, res control.SourceInspectResult) control.SourceInspectResult
}

// PermPlan is a plan of permission changes for a folder. Changed is the number of paths it changes and Summary
// the lines to show the person; the handle is the host side's own data and opaque here.
type PermPlan struct {
	Changed int
	Summary []string
	handle  any
}

// NewPermPlan returns a plan that carries handle for the host side.
func NewPermPlan(changed int, summary []string, handle any) PermPlan {
	return PermPlan{Changed: changed, Summary: summary, handle: handle}
}

// Handle returns what NewPermPlan was given.
func (p PermPlan) Handle() any { return p.handle }

// Empty reports whether the plan changes nothing.
func (p PermPlan) Empty() bool { return p.handle == nil }

// LabelWarning is the answer of a Grant that bound the folder but could not give it the SELinux label; the person
// sees it as a warning, and 'qhost doctor' names and repairs it.
type LabelWarning struct {
	Path string
	Err  error
}

func (w LabelWarning) Error() string { return w.Err.Error() }
