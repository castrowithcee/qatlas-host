package selinux

import (
	"context"
	"errors"
	"io/fs"
	"path"
	"path/filepath"
)

// containerType is the type of the files that a container confined by SELinux may use.
const containerType = "container_file_t"

// Active reports whether SELinux runs, enforcing or permissive.
func (h Host) Active() (bool, error) {
	mode, err := h.Mode()
	return err == nil && mode.Active(), err
}

// PlaceLabel returns the label that data copied to p takes over from there: the one of p or, while p does not exist, of
// the nearest folder above it. Where only the folder of p is one for containers, its label counts. It is empty where
// SELinux is not active.
func (h Host) PlaceLabel(p string) (string, error) {
	if active, err := h.Active(); err != nil || !active {
		return "", err
	}
	got, err := h.nearestLabel(p)
	if err != nil || contextType(got) == containerType {
		return got, err
	}
	above, err := h.nearestLabel(path.Dir(p))
	if err == nil && contextType(above) == containerType {
		return above, nil
	}
	return got, err
}

func (h Host) nearestLabel(p string) (string, error) {
	for {
		got, err := h.label(h.path(p))
		if !errors.Is(err, fs.ErrNotExist) || p == path.Dir(p) {
			return got, err
		}
		p = path.Dir(p)
	}
}

// SetTree gives p and everything below it the label of a place for containers, also its private category. Any other label
// must not take the one for containers from data that has it, so it counts as in SettleTree.
func (h Host) SetTree(ctx context.Context, p, label string) error {
	if contextType(label) != containerType {
		return h.SettleTree(ctx, p, label)
	}
	return h.relabel(ctx, p, func(got string) bool { return got == label }, "chcon", "-R", "-h", label, p)
}

// SettleTree brings p and everything below it, copied there over a place with the label place, to the types of that
// place: the one for containers where they use it, else those of the policy. A type an administrator chose and the
// policy calls customizable stays, as does each private category. An empty label changes nothing.
func (h Host) SettleTree(ctx context.Context, p, place string) error {
	switch {
	case place == "":
		return nil
	case contextType(place) == containerType:
		return h.relabel(ctx, p, func(got string) bool { return contextType(got) == containerType }, "chcon", "-R", "-h", "-t", containerType, p)
	}
	return Plan{steps: []step{h.command("restorecon", "-R", p)}}.Apply(ctx)
}

// relabel runs argv when an entry of the tree p has a label that is not right. A file system with one label for all its
// files, such as NFS, refuses another one, so argv must not run where nothing differs.
func (h Host) relabel(ctx context.Context, p string, right func(label string) bool, argv ...string) error {
	differs := false
	err := filepath.WalkDir(h.path(p), func(name string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		got, err := h.label(name)
		if err != nil || right(got) {
			return err
		}
		differs = true
		return fs.SkipAll
	})
	if err != nil || !differs {
		return err
	}
	return Plan{steps: []step{h.command(argv...)}}.Apply(ctx)
}
