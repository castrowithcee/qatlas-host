package recipe

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

// Correction is a change of the steps or templates of a recipe that a host needs too where the tool is installed already.
// A change that such a host can do without only raises Recipe.Revision.
type Correction struct {
	// Revision is the Recipe.Revision that brought it.
	Revision int
	// What says in one sentence what it changes; a person reads it before the correction is applied.
	What Text
	// Backend ("apt" or "dnf") and RHELMajors limit it to the hosts that need it; empty means every host.
	Backend    string
	RHELMajors []string
	// Setup says that it is in a package, a package source or a service that starts. New settings do not touch these, so
	// recipe.configure does not bring it, and a tool that was taken over does not need it.
	//
	// shortcut: a sign-in, the read key of CrowdSec and a Merge are never made again, add them to the parts of
	// recipe.correct once a correction is in one.
	Setup bool
	// Sign, when set, tells the hosts that need it from those that do not, for a change older than the stored revisions.
	Sign *Sign
}

// Sign is a text in a file that only a host without the correction has.
type Sign struct{ Path, Text string }

func (r Recipe) checkCorrections() error {
	for _, c := range r.Corrections {
		if err := c.validate(r); err != nil {
			return fmt.Errorf("recipe %s: %w", r.Name, err)
		}
	}
	return nil
}

func (c Correction) validate(r Recipe) error {
	switch {
	case c.Revision < 1 || c.Revision > r.Revision:
		return fmt.Errorf("the correction names the revision %d, the recipe has %d", c.Revision, r.Revision)
	case c.What.EN == "" || c.What.DE == "":
		return errors.New("a correction needs a sentence in English and German")
	case c.Backend != "" && c.Backend != "apt" && c.Backend != "dnf":
		return fmt.Errorf("%q is not a package manager", c.Backend)
	case c.Sign != nil && (!filepath.IsAbs(c.Sign.Path) || filepath.Clean(c.Sign.Path) != c.Sign.Path || c.Sign.Text == ""):
		return errors.New("the sign of a correction needs a clean absolute path and a text")
	}
	return nil
}

func (c Correction) concerns(env pkgmgr.Env) bool {
	if c.Backend != "" && c.Backend != pkgmgr.BackendName(env) {
		return false
	}
	if len(c.RHELMajors) == 0 {
		return true
	}
	_, major := pkgmgr.RHELFacts(env.FS)
	return slices.Contains(c.RHELMajors, major)
}

// Pending is what this release of qhost corrects on a host where the tool is installed already.
type Pending struct {
	// Changes say what the correction changes, none that there is nothing to correct.
	Changes []Text
	// Restarts are the services that restart if they run, or the stack whose containers are made again.
	Restarts []string
	// Setup says that a package, a package source or a service that starts is part of it.
	Setup bool
	// Unread is a file that tells whether there is something to correct and that this process may not read; root may.
	Unread string
}

// The states of Pending as the outputs name them; empty means that there is nothing to correct.
const (
	CorrectionAvailable = "available"
	CorrectionNeedsRoot = "needs-root"
)

// State names p in a word.
func (p Pending) State() string {
	switch {
	case len(p.Changes) > 0:
		return CorrectionAvailable
	case p.Unread != "":
		return CorrectionNeedsRoot
	}
	return ""
}

// Pending compares what qhost last set up with this release. It reads only and never takes a change by hand for a
// correction: the revision in the state file tells about steps and templates, and an image counts only where this release
// brings a higher version than the one qhost wrote and the one that is there. A tool that was taken over counts only once
// qhost wrote its files.
func (r Recipe) Pending(d Detection, st State, env pkgmgr.Env) Pending {
	var p Pending
	if d.Entry == nil || d.Stale || d.Status == Missing || !d.Entry.setUpByQhost() {
		return p
	}
	for _, c := range r.missingCorrections(*d.Entry, env) {
		p.Setup = p.Setup || c.Setup
		if c.unread {
			p.Unread = c.Sign.Path
			continue
		}
		p.Changes = append(p.Changes, c.What)
	}
	images, unread := r.newerImages(*d.Entry, st)
	p.Changes, p.Unread = append(p.Changes, images...), cmp.Or(p.Unread, unread)
	// Without its packages a tool is damaged, not old, unless the correction is what brings them.
	if p.State() == "" || (d.Status == Partial && !p.Setup) {
		return Pending{}
	}
	if _, container := r.Stack(); container {
		p.Restarts = []string{"stack " + r.Name}
	} else if r.WritesFiles() {
		p.Restarts = r.Units()
	}
	return p
}

// SetupPending says that a correction is missing that recipe.configure does not bring.
func (r Recipe) SetupPending(e Entry, env pkgmgr.Env) bool {
	return slices.ContainsFunc(r.missingCorrections(e, env), func(c missingCorrection) bool { return c.Setup })
}

// WritesFiles says that a File step belongs to the recipe, so that its services have a new configuration to read.
func (r Recipe) WritesFiles() bool {
	return slices.ContainsFunc(r.Steps, func(s Step) bool { _, ok := s.(File); return ok })
}

// setUpByQhost says that qhost installed the tool or wrote its files later. A take-over alone writes one journal ID, every
// change of the settings after it another.
func (e Entry) setUpByQhost() bool { return e.Origin == OriginInstalled || len(e.Journal) > 1 }

type missingCorrection struct {
	Correction
	// unread says that the file of Sign cannot be read.
	unread bool
}

// missingCorrections are the corrections for this host that came after the entry was written. An entry without a revision
// is older than all of them.
func (r Recipe) missingCorrections(e Entry, env pkgmgr.Env) []missingCorrection {
	var out []missingCorrection
	for _, c := range r.Corrections {
		if c.Revision <= e.Revision || (c.Setup && e.Origin != OriginInstalled) || !c.concerns(env) {
			continue
		}
		m := missingCorrection{Correction: c}
		if c.Sign != nil {
			data, err := fs.ReadFile(env.FS, strings.TrimPrefix(c.Sign.Path, "/"))
			switch {
			case errors.Is(err, fs.ErrNotExist), err == nil && !strings.Contains(string(data), c.Sign.Text):
				continue
			case err != nil:
				m.unread = true
			}
		}
		out = append(out, m)
	}
	return out
}

// newerImages are the images of a container recipe that this release brings in a higher version, or the file that would
// tell. The state file tells what qhost wrote last, so a version that a person lowered by hand stays unmentioned; one of a
// release that did not record it counts as written by qhost.
func (r Recipe) newerImages(e Entry, st State) (changes []Text, unread string) {
	stack, ok := r.Stack()
	if !ok {
		return nil, ""
	}
	values, err := r.Check(e.Settings)
	if err != nil {
		return nil, "" // recipe.correct refuses such settings with the reason
	}
	files, err := stack.render(r, "", values)
	if err != nil {
		return nil, ""
	}
	path := StackDir(r.Name) + "/" + composeFile
	i := slices.IndexFunc(files, func(f RenderedFile) bool { return f.Path == path })
	ours := Images{}.Of(path, files[i].Content)
	if mark, known := st.Files[path]; known {
		maps.DeleteFunc(ours, func(service, ref string) bool { return !higher(ref, mark.Images[service]) })
	}
	if len(ours) == 0 {
		return nil, ""
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ""
	}
	if err != nil {
		return nil, path
	}
	now := Images{}.Of(path, data)
	for _, service := range slices.Sorted(maps.Keys(ours)) {
		if higher(ours[service], now[service]) {
			from, to := withoutDigest(now[service]), withoutDigest(ours[service])
			changes = append(changes, Text{EN: fmt.Sprintf("The container %s goes from %s to %s.", service, from, to),
				DE: fmt.Sprintf("Der Container %s wechselt von %s auf %s.", service, from, to)})
		}
	}
	return changes, ""
}

func withoutDigest(ref string) string {
	ref, _, _ = strings.Cut(ref, "@")
	return ref
}
