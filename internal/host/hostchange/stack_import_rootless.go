package hostchange

import (
	"archive/tar"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"slices"
	"strings"
	"syscall"

	"github.com/castrowithcee/qatlas-host/internal/host/ownermap"
)

// The import into a rootless engine. The private folder of root holds every file with the number its owner has in the
// engine here, since the archive is unpacked with these. The folders and volumes belong to the user of the engine, who
// could swap a folder for a link at any time, so root never writes or deletes in them: a process that is confined to the
// user namespace of the engine does (package ownermap), also when the import is taken back. Docker is asked as the user.

// captureRootlessImport refuses an import that would fail, before anything is made.
func captureRootlessImport(ctx context.Context, r StackImportRequest, passphrase string) error {
	ctx, eng, err := stackImport.Engine(ctx, r.Engine)
	if err != nil {
		return Refusef("the import needs the deploy service of the engine %s: %v. If it is not set up, do that with 'sudo qhost deploy-service setup --rootless <user>'. qhost changed nothing", r.Engine, err)
	}
	if err := stackImport.Ready(ctx); err != nil {
		return Refusef("the import needs the deploy service of the engine %s, which cannot be asked: %v. qhost changed nothing", r.Engine, err)
	}
	if err := checkNewFolder(r.Folder); err != nil {
		return err
	}
	x := &importRun{r: r, eng: eng}
	_, byRoot, err := x.missing()
	if err != nil {
		return err
	}
	// The folder is not there yet, so pruning it only proves that a process can run in the engine.
	job, dir := ownermap.JobCheck, r.Folder
	if r.Into != "" {
		dir = x.place()
	} else if byRoot {
		job = ownermap.JobPrune
	}
	if err := x.inside(ctx, job, dir); err != nil {
		return Refusef("the stack cannot get the folder %s: %v. Name a folder in a place of root, such as /srv, or in one of the user of the engine. qhost changed nothing", r.Folder, err)
	}
	if err := stackImport.Check(ctx, r, passphrase, true); err != nil {
		return Refusef("%v", err)
	}
	return nil
}

func rootlessImportSentence(r StackImportRequest) string {
	user := strings.TrimPrefix(r.Engine, RootlessPrefix)
	var b strings.Builder
	b.WriteString("Import the stack of the archive " + r.File + " into the rootless engine of " + user + ", ")
	if r.Into != "" {
		b.WriteString("as the new folder " + r.Folder + " of its source " + r.Into + ". ")
	} else {
		b.WriteString("into the new folder " + r.Folder + ", which belongs to " + user + " and becomes a local source without a remote with the stack at its root. ")
	}
	b.WriteString("qhost opens the archive with its passphrase, unpacks it into a private folder and checks that it is the file you saw the preview of. " +
		"The owners of its files are numbers of the range the old engine had; each, also in ACLs, gets the number it has in the range of the engine here, and one that has none ends the import before anything is made. " +
		"Then the named volumes are created and filled and the files of the stack put to their place with the rights of the engine alone, not as root, ")
	if r.Into != "" {
		b.WriteString("the files that define the stack are committed together with its settings file, and the commit is pushed when the source has a remote. ")
	} else {
		b.WriteString("and the files that define the stack are committed. ")
	}
	b.WriteString("The deploy service of the engine pulls the images, loads the dumps into the databases, starts the stack and waits for its first run. " +
		"The stack may then do whatever its compose files say with the rights of " + user + ", as the preview lists it. " +
		"Once that run succeeded, qhost opens the ports of the old host as the preview lists them, each as a change of its own (" + ActionFirewallOpen + "); one that fails is taken back alone and the import stands. A route is only named, with the command to add it. " +
		"If a step before that fails or you interrupt it, qhost takes everything back that the import made, with the images it pulled")
	if r.Into != "" {
		b.WriteString(", and reverts its commit with another one. The source, its other stacks, the archive and the old host stay as they are.")
	} else {
		b.WriteString(". The archive and the old host stay as they are.")
	}
	return b.String()
}

// attach makes the import one into the engine eng, which is nil for the system engine.
func (x *importRun) attach(eng *RootlessEngine) error {
	if eng == nil {
		return nil
	}
	ids, err := ownermap.Check(eng.IDs)
	if err != nil {
		return err
	}
	if err := checkRestorePath(eng.Volumes); err != nil {
		return fmt.Errorf("the folder of the volumes of the engine: %w", err)
	}
	uid, _ := ids.UID.Outside(0)
	gid, ok := ids.GID.Outside(0)
	if uid == 0 || !ok {
		return errors.New("the range of the engine has no user that is root in its containers")
	}
	x.eng, x.uid, x.gid = eng, int(uid), int(gid)
	x.h.volumes, x.h.dumps = eng.Volumes, path.Dir(RootlessStageDir(eng.User, "x"))
	x.h.run = x.h.runAs(x.uid, x.gid)
	return nil
}

func rootlessSocket(uid int) string { return fmt.Sprintf("unix:///run/user/%d/docker.sock", uid) }

// runAsUser is runImportCommand with no right but those of the user of a rootless engine, for the programs that ask its
// engine: what the engine answers never reaches a process of root but as text. A session of its own keeps the user away
// from the terminal of the person.
func runAsUser(uid, gid int) func(context.Context, ...string) (string, error) {
	return func(ctx context.Context, argv ...string) (string, error) {
		cmd := systemCommand(ctx, Command{Argv: argv})
		cmd.Dir, cmd.Env = "/", append(cmd.Env, "DOCKER_HOST="+rootlessSocket(uid))
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Credential: &syscall.Credential{Uid: uint32(uid), Gid: uint32(gid)}}
		return importOutput(ctx, cmd)
	}
}

func importOutput(ctx context.Context, cmd *exec.Cmd) (string, error) {
	out, err := cmd.Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		if text := strings.TrimSpace(string(exit.Stderr)); text != "" {
			err = fmt.Errorf("%s: %w: %s", cmd.Args[0], err, text)
		}
	}
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	return string(out), err
}

// inside runs a job on the folders with the rights of the rootless engine.
func (x *importRun) inside(ctx context.Context, job string, folders ...string) error {
	return inEngine(ctx, x.eng.IDs, job, folders, nil)
}

// checkStage reads once more what was unpacked: every owner and ACL must be one of the engine.
func (x *importRun) checkStage(ctx context.Context) error {
	if x.eng == nil {
		return nil
	}
	trees := []ownermap.Tree{{Dir: path.Join(x.h.stage, "stack"), Name: "stack"}}
	for _, v := range x.parts.Volumes {
		trees = append(trees, ownermap.Tree{Dir: path.Join(x.h.stage, "volumes", v.Key), Name: path.Join("volumes", v.Key)})
	}
	return ownermap.Shift{From: x.eng.IDs, To: x.eng.IDs}.CheckTrees(ctx, trees)
}

// fill copies the content of the folder from of the private folder into the folder to, which is made when it is missing.
func (x *importRun) fill(ctx context.Context, from, to string) error {
	if x.eng == nil {
		return x.copy(ctx, from, to)
	}
	return inEngine(ctx, x.eng.IDs, ownermap.JobPlace, []string{to}, func(w io.Writer) error {
		return ownermap.Shift{From: x.eng.IDs, To: x.eng.IDs}.Write(ctx, w, from)
	})
}

// remove removes a folder of the stack or its source with everything in it; a missing one is no error.
func (x *importRun) remove(ctx context.Context, dir string) error {
	if x.eng == nil {
		return os.RemoveAll(dir)
	}
	return x.inside(ctx, ownermap.JobClear, dir)
}

// missing lists the folders above the folder of the stack that are not there, the topmost first. byRoot says that only
// root can change a folder on the way, so that root makes them: the user of the engine could not, nor could anybody swap
// one for a link meanwhile.
func (x *importRun) missing() (dirs []string, byRoot bool, err error) {
	byRoot = true
	for dir := path.Dir(x.r.Folder); ; dir = path.Dir(dir) {
		info, err := os.Lstat(dir)
		if errors.Is(err, fs.ErrNotExist) {
			dirs = append(dirs, dir)
			continue
		}
		if err != nil {
			return nil, false, err
		}
		byRoot = byRoot && rootOnly(info)
		if dir == "/" {
			slices.Reverse(dirs)
			return dirs, byRoot, nil
		}
	}
}

// rootOnly tells whether only root can change the entries of the folder; tests replace it.
var rootOnly = func(info fs.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && info.IsDir() && st.Uid == 0 && info.Mode().Perm()&0o022 == 0
}

// makeEngineFolder makes the folder for the user of the engine where only root can; elsewhere fill makes it.
func (x *importRun) makeEngineFolder() error {
	dirs, byRoot, err := x.missing()
	if err != nil {
		return err
	}
	if x.byRoot = byRoot; !byRoot {
		x.parents = dirs
		return checkNewFolder(x.r.Folder)
	}
	if err := x.makeFolder(); err != nil {
		return err
	}
	return x.h.chown(x.r.Folder, x.uid, x.gid)
}

// placeFolder fills the folder of a source of its own. A failure can come after the folder was made, so it is looked at
// in any case: what is there goes when the import is taken back.
func (x *importRun) placeFolder(ctx context.Context, from string) error {
	err := x.fill(ctx, from, x.r.Folder)
	if info, lerr := os.Lstat(x.r.Folder); lerr == nil {
		x.folder = info
	} else if err == nil {
		err = lerr
	}
	return err
}

// stageInto puts the stack folder and its settings into a folder of the private folder as the hidden folder of the source
// has them, and fills that one in one step.
func (x *importRun) stageInto(ctx context.Context, from string) error {
	place := path.Join(x.h.stage, StackImportPlace)
	if err := os.Mkdir(place, 0o700); err != nil {
		return err
	}
	ignore := path.Join(place, ".gitignore")
	if err := errors.Join(x.own(place, 0o700), os.WriteFile(ignore, []byte("*\n"), 0o600), x.own(ignore, 0o600), os.Rename(from, path.Join(place, path.Base(x.r.Folder)))); err != nil {
		return err
	}
	settings := path.Join(x.h.stage, StackImportSettings)
	if _, err := os.Lstat(settings); err == nil {
		if err := errors.Join(x.own(settings, 0o644), os.Rename(settings, path.Join(place, StackImportSettings))); err != nil {
			return err
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return x.fill(ctx, place, x.place())
}

// placeEngineDumps fills the folder the deploy service of the engine reads the dumps from.
func (x *importRun) placeEngineDumps(ctx context.Context) error {
	if len(x.parts.Dumps) == 0 {
		return nil
	}
	from := path.Join(x.h.stage, "load")
	if err := errors.Join(os.Mkdir(from, 0o700), x.own(from, 0o700)); err != nil {
		return err
	}
	for _, d := range x.parts.Dumps {
		to := path.Join(from, d.File)
		if err := errors.Join(x.placeDump(path.Join(x.h.stage, "dumps", d.File), to), x.own(to, 0o600)); err != nil {
			return fmt.Errorf("the dump of %s: %w", d.Service, err)
		}
	}
	x.dumps = true
	return x.fill(ctx, from, path.Join(x.h.dumps, x.parts.Stack))
}

// clearEngineFolder empties the folder in the engine and, where root made it in a folder only root can change, removes it
// as root, which no longer deletes anything of the user then.
func (x *importRun) clearEngineFolder(ctx context.Context) error {
	if !x.byRoot {
		return x.inside(ctx, ownermap.JobClear, x.r.Folder)
	}
	nothing := func(w io.Writer) error { return tar.NewWriter(w).Close() }
	if err := inEngine(ctx, x.eng.IDs, ownermap.JobPlace, []string{x.r.Folder}, nothing); err != nil {
		return err
	}
	return os.Remove(x.r.Folder)
}

// removeParents removes the folders made above the folder as far as they are empty.
func (x *importRun) removeParents(ctx context.Context) {
	dirs := slices.Clone(x.parents)
	slices.Reverse(dirs)
	if x.eng != nil && !x.byRoot {
		if len(dirs) > 0 {
			_ = x.inside(ctx, ownermap.JobPrune, dirs...)
		}
		return
	}
	for _, dir := range dirs {
		// One that somebody uses meanwhile is not empty and stays.
		_ = os.Remove(dir)
	}
}

// docker is the command by which a person gives the arguments to the engine of the stack.
func (x *importRun) docker(args string) string {
	if x.eng == nil {
		return "'sudo docker " + args + "'"
	}
	return "'sudo -u " + x.eng.User + " docker -H " + rootlessSocket(x.uid) + " " + args + "'"
}

// stuckEngine is stuck for a rootless engine, whose stacks 'stack remove' does not take.
func (x *importRun) stuckEngine(cause, err error) error {
	todo := []string{x.docker("compose -p " + x.parts.Stack + " down -v")}
	for _, v := range x.volumes {
		todo = append(todo, x.docker("volume rm "+v)+" if it is still there")
	}
	if x.r.Into != "" {
		todo = append(todo, "delete the folder "+x.r.Folder+" and the settings file .qatlas/qhost/"+x.parts.Stack+".yaml in the source "+x.r.Into+" and commit that with 'sudo qhost source commit'")
	} else {
		todo = append(todo, "'sudo qhost source remove "+x.r.Folder+"'", "'sudo rm -r "+x.r.Folder+"'")
	}
	return fmt.Errorf("%w; the import could not be taken back, since the deploy service of the engine %s did not remove the stack (%v)%s. Still there are the folder %s with the stack %s, "+
		"its containers and its volumes; nothing else was deleted. Remove them in this order: %s. The archive is unchanged", cause, x.r.Engine, err, x.reverted(), x.r.Folder, x.parts.Stack, strings.Join(todo, ", "))
}
