package toolrelease

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// HelperCommand is the hidden command of qhost that Run starts as the user of the target and that calls ServeInput.
var HelperCommand = []string{"software", "as-user"}

const (
	jobTimeout = 2 * time.Minute
	// maxAnswer bounds the output of the process of the user.
	maxAnswer = 64 << 10
)

// errNoAccess says that this process may not act for the user of the target.
var errNoAccess = errors.New("only root or the user of the target may do that")

// Run does a job at the target with the rights of its user. Tests replace it.
var Run = func(ctx context.Context, t Target, r Request, archive []byte) (Report, error) {
	switch os.Geteuid() {
	case t.UID:
		return Serve(ctx, r, bytes.NewReader(archive))
	case 0:
		return runAsUser(ctx, t, r, archive)
	}
	return Report{}, errNoAccess
}

// runAsUser starts qhost again with the IDs and groups of the user, an environment of its own and no other open file.
func runAsUser(ctx context.Context, t Target, r Request, archive []byte) (Report, error) {
	exe, err := os.Executable()
	if err != nil {
		return Report{}, err
	}
	head, err := json.Marshal(r)
	if err != nil {
		return Report{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, jobTimeout)
	defer cancel()
	cmd := command(ctx, exe, HelperCommand...)
	cmd.SysProcAttr.Credential = &syscall.Credential{Uid: uint32(t.UID), Gid: uint32(t.GID), Groups: t.Groups}
	cmd.Env = environment(t.Home)
	cmd.Stdin = io.MultiReader(bytes.NewReader(append(head, '\n')), bytes.NewReader(archive))
	out, problem := &limited{max: maxAnswer}, &limited{max: maxAnswer}
	cmd.Stdout, cmd.Stderr = out, problem
	if err := cmd.Run(); err != nil {
		return Report{}, fmt.Errorf("with the rights of %s: %w: %s", t.User, err, oneLine(string(problem.data)))
	}
	var rep Report
	if err := json.Unmarshal(out.data, &rep); err != nil {
		return Report{}, errors.New("the process of the user gave an answer that cannot be read")
	}
	return r.checked(rep)
}

// oneLine makes the text of a process of the user safe to show.
func oneLine(s string) string {
	s = strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return ' '
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	return s[:min(len(s), 600)]
}

// ServeInput does the job that Run writes to in and writes the report to out.
func ServeInput(ctx context.Context, in io.Reader, out io.Writer) error {
	dec := json.NewDecoder(in)
	dec.DisallowUnknownFields()
	var r Request
	if err := dec.Decode(&r); err != nil {
		return fmt.Errorf("read the request: %w", err)
	}
	rest := io.MultiReader(dec.Buffered(), in)
	if _, err := io.CopyN(io.Discard, rest, 1); err != nil { // the end of the line
		return fmt.Errorf("read the request: %w", err)
	}
	rep, err := Serve(ctx, r, rest)
	if err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(rep)
}

// Look reports what is there of the tool at the target.
func Look(ctx context.Context, t Target, rel recipe.Release) (Report, error) {
	return Run(ctx, t, request(jobLook, t, rel), nil)
}

// Install writes the files of the verified archive to the target. One that is there stays as it is.
func Install(ctx context.Context, t Target, rel recipe.Release, archive []byte) error {
	_, err := Run(ctx, t, request(jobInstall, t, rel), archive)
	return err
}

// Remove removes the files of sums, each only with this SHA-256, and then those of dirs that are empty.
func Remove(ctx context.Context, t Target, rel recipe.Release, sums map[string]string, dirs []string) error {
	r := request(jobRemove, t, rel)
	r.Sums, r.Folders = sums, dirs
	_, err := Run(ctx, t, r, nil)
	return err
}

// Find looks for the tool of a release on the host with the root file system fsys, for the detection of a recipe. An
// empty user is the one Resolve takes for the person who runs this process. It changes nothing.
func Find(ctx context.Context, fsys fs.FS, rel recipe.Release, user string) recipe.ReleaseFound {
	if fsys == nil {
		return recipe.ReleaseFound{}
	}
	t, err := Resolve(Accounts(fsys), rel, user, caller())
	if err != nil {
		return recipe.ReleaseFound{}
	}
	rep, err := Look(ctx, t, rel)
	if err == nil {
		_, there := rep.Files[binEntry(rel)]
		return recipe.ReleaseFound{There: there, Version: rep.Version}
	}
	there, err := exists(t.Program(rel))
	return recipe.ReleaseFound{There: there, Unknown: err != nil}
}

// caller is the UID of the person behind this process, 0 for root itself.
func caller() int {
	if uid := os.Geteuid(); uid != 0 {
		return uid
	}
	uid, err := strconv.Atoi(os.Getenv("SUDO_UID"))
	if err != nil || uid < 0 {
		return 0
	}
	return uid
}
