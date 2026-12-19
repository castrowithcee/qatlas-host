package hostchange

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/ownermap"
)

// undo takes back what the import made, after cause, and says how the host stands. It does not depend on the context of
// the import, which may have ended.
func (x *importRun) undo(cause error) error {
	_, _ = fmt.Fprintln(x.progress, "The import failed; taking everything back ...")
	ctx, cancel := context.WithTimeout(context.WithoutCancel(x.ctx), stackDataTimeout)
	defer cancel()
	clear := func() error { return x.clearFolder(ctx) }
	if x.r.Into != "" {
		x.asked = x.taken(ctx) && x.asked
		clear = func() error { return x.removeFolder(ctx) }
	}
	if x.asked {
		var err error
		if x.revert, err = stackImport.Remove(ctx, x.r, x.parts.Stack, clear); err != nil {
			// The stack may still run on the folder and the volumes, so neither goes.
			if x.r.Into != "" {
				_ = x.remove(ctx, x.withdrawn())
			}
			return x.stuck(cause, err)
		}
	}
	// left is what is still there with the reason and how it goes away, notes are things that do no harm.
	var left, notes []string
	keep := func(err error, what, todo string) {
		if err != nil {
			left = append(left, fmt.Sprintf("%s (%v): %s", what, err, todo))
		}
	}
	if x.access != (StackImportAccess{}) {
		keep(stackImport.Revoke(ctx, x.r.Folder, x.access), "the access of the deploy service to the folder", "'sudo qhost doctor' names what is missing")
	}
	if x.r.Into != "" {
		keep(x.remove(ctx, x.withdrawn()), "the hidden folder "+x.withdrawn(), "delete it with 'sudo rm -r "+x.withdrawn()+"'")
	} else if x.folder != nil {
		keep(x.removeFolder(ctx), "the folder "+x.r.Folder, "look at what is in it, then delete it with 'sudo rm -r "+x.r.Folder+"'")
	}
	x.removeParents(ctx)
	for _, v := range x.volumes {
		there, err := x.volumeThere(ctx, v)
		if there {
			_, err = x.h.run(ctx, "docker", "volume", "rm", "--", v)
		}
		keep(err, "the volume "+v, "delete it with "+x.docker("volume rm "+v))
	}
	if x.dumps {
		dir := path.Join(x.h.dumps, x.parts.Stack)
		keep(x.remove(ctx, dir), "the dumps in "+dir, "delete them with 'sudo rm -r "+dir+"'")
	}
	notes = append(notes, x.removeImages(ctx)...)
	keep(os.RemoveAll(x.h.stage), "the private folder "+x.h.stage, "the next import empties it")

	text := "everything the import made was taken back, nothing is left of it on this host; the archive is unchanged"
	if len(left) > 0 {
		text = "the import was taken back, but this is left: " + strings.Join(left, "; ") + ". The archive is unchanged"
	}
	text += x.reverted()
	if len(notes) > 0 {
		text += ". Note: " + strings.Join(notes, "; ")
	}
	return fmt.Errorf("%w; %s", cause, text)
}

// stuck is the error of an import whose stack the deploy service did not let go.
func (x *importRun) stuck(cause, err error) error {
	if h := StackHandoverOf(x.ctx); h != nil {
		h.Stuck = true
	}
	if x.eng != nil {
		return x.stuckEngine(cause, err)
	}
	if x.r.Into != "" {
		return x.stuckInto(cause, err)
	}
	todo := []string{"'sudo qhost stack remove " + x.parts.Stack + "'", "'sudo qhost source remove " + x.r.Folder + "'", "'sudo rm -r " + x.r.Folder + "'"}
	for _, v := range x.volumes {
		todo = append(todo, "'sudo docker volume rm "+v+"' if it is still there")
	}
	return fmt.Errorf("%w; the import could not be taken back, since the deploy service did not remove the stack (%v). Still there are the folder %s with the stack %s, "+
		"its containers and its volumes; nothing else was deleted. Remove them in this order: %s. The archive is unchanged", cause, err, x.r.Folder, x.parts.Stack, strings.Join(todo, ", "))
}

// checkOwnFolder refuses to delete in the folder when it is not the one the import made or something is mounted in it.
func (x *importRun) checkOwnFolder() error {
	info, err := os.Lstat(x.r.Folder)
	if err != nil {
		return err
	}
	if !os.SameFile(info, x.folder) {
		return errors.New("it is not the folder the import made any more")
	}
	mounts, err := x.h.mounts()
	if err != nil {
		return err
	}
	for _, m := range mounts {
		if lexicallyUnder(x.r.Folder, m) {
			return fmt.Errorf("something is mounted at %s", m)
		}
	}
	return nil
}

func (x *importRun) removeFolder(ctx context.Context) error {
	err := x.checkOwnFolder()
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if x.eng != nil {
		return x.clearEngineFolder(ctx)
	}
	return os.RemoveAll(x.r.Folder)
}

// clearFolder empties the folder but for the repository and the settings, which the deploy service needs to finish.
func (x *importRun) clearFolder(ctx context.Context) error {
	if err := x.checkOwnFolder(); err != nil {
		return err
	}
	if x.eng != nil {
		return x.inside(ctx, ownermap.JobStrip, x.r.Folder)
	}
	entries, err := os.ReadDir(x.r.Folder)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.Name() != ".git" && e.Name() != ".qatlas" {
			if err := os.RemoveAll(path.Join(x.r.Folder, e.Name())); err != nil {
				return err
			}
		}
	}
	return nil
}

// removeImages deletes the images that came with the import. One that something else uses meanwhile stays, as does one
// that cannot be told; that is only a note.
func (x *importRun) removeImages(ctx context.Context) (notes []string) {
	if !x.looked || !x.asked {
		return nil
	}
	var gone []string
	for _, ref := range x.parts.Images {
		if there, _ := x.imageThere(ctx, ref); there && !x.images[ref] {
			gone = append(gone, ref)
		}
	}
	built, err := x.builtImages(ctx)
	if err != nil {
		notes = append(notes, "the images cannot be listed: "+err.Error())
	}
	for id := range built {
		if !x.built[id] {
			gone = append(gone, id)
		}
	}
	for _, ref := range gone {
		if _, err := x.h.run(ctx, "docker", "image", "rm", "--", ref); err != nil {
			notes = append(notes, "the image "+ref+" stays: "+err.Error())
		}
	}
	return notes
}
