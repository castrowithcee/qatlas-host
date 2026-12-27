package pkgmgr

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os/exec"
	"slices"
	"strings"
	"time"
)

// ChangedProgram is a program, library or kernel module whose content is not the one its package brought.
type ChangedProgram struct {
	// Path is canonical: with a merged /usr it begins with /usr.
	Path, Package string
	// SHA256 is the checksum of what lies there now, in hex. For a file it is that of its content. For a link it also
	// covers where the link leads and the content there, for anything else its kind.
	SHA256 string
}

// Verification is what a comparison of the installed programs with their packages found.
type Verification struct {
	// Changed is sorted by path. Each entry was read again by this program, so it holds even when the rest failed.
	Changed []ChangedProgram
	// Compared counts the programs for which the package manager keeps a checksum.
	Compared int
	// WithoutSums counts the packages with programs that keep no checksum, so nothing can be said about these.
	WithoutSums int
	// Unread counts the programs nobody could read, TooMany says that Changed ends early.
	Unread  int
	TooMany bool
	// Warning is what the tool complained about; it may have left out packages.
	Warning string
}

// Complete reports whether every program with a checksum was compared.
func (v Verification) Complete() bool { return v.Unread == 0 && !v.TooMany && v.Warning == "" }

// DatabaseError says that the package manager could not compare its files, or that its database lacks packages.
type DatabaseError struct{ Text string }

func (e *DatabaseError) Error() string {
	return "the files cannot be compared with their packages: " + e.Text
}

// VerifyTool runs a program and returns its output, its complaints and its exit code; err says that it did not run to
// its end.
type VerifyTool func(ctx context.Context, name string, args ...string) (stdout, stderr []byte, code int, err error)

// RunVerifyTool runs the program of the host, without a shell.
func RunVerifyTool(ctx context.Context, name string, args ...string) (stdout, stderr []byte, code int, err error) {
	var out, complaints bytes.Buffer
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env, cmd.Stdout, cmd.Stderr, cmd.WaitDelay = systemEnv, &out, &complaints, 5*time.Second
	err = cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.Exited() {
		err = nil
	}
	return out.Bytes(), complaints.Bytes(), cmd.ProcessState.ExitCode(), err
}

// MaxChanged bounds the result; more means that something else than a program is wrong, such as a restored database.
const MaxChanged = 1000

// suspect is a file the tool names. told says that its content or the place a link leads to is not as packaged.
type suspect struct {
	path string
	told bool
}

// verified is what the tool of one package manager says; the suspects are still to be looked at.
type verified struct {
	suspects              []suspect
	compared, withoutSums int
	warning               string
}

// VerifyPrograms compares the programs, libraries and kernel modules that packages brought with the checksums of the
// packages. It needs root to read them all and changes nothing. Only the content counts, or that something else than a
// file lies there now. A missing program does not count: there is nothing that could run in its place, and no content that
// someone could mark as known. An error leaves out what was not compared; what Changed holds then still counts.
func VerifyPrograms(ctx context.Context, env Env, run VerifyTool) (Verification, error) {
	be := Detect(env)
	if be == nil {
		return Verification{}, ErrUnsupported
	}
	canon := usrMerged(env.FS)
	got, verifyErr := packageFilesOf[be.Name()].verify(ctx, env, run, canon)
	v := Verification{Compared: got.compared, WithoutSums: got.withoutSums, Warning: got.warning}
	if err := v.judge(ctx, env, canon, got.suspects); err != nil {
		return v, errors.Join(verifyErr, err)
	}
	return v, verifyErr
}

// judge looks at each suspect itself: packages may have changed since the tool ran, and the tool does not say what lies
// there now.
func (v *Verification) judge(ctx context.Context, env Env, canon func(string) string, suspects []suspect) error {
	told := map[string]bool{}
	for _, s := range suspects {
		if p := canon(s.path); mayBeProgram(p) {
			told[p] = told[p] || s.told
		}
	}
	paths := slices.Sorted(func(yield func(string) bool) {
		for p := range told {
			if !yield(p) {
				return
			}
		}
	})
	if len(paths) > maxOwnerPaths {
		paths, v.TooMany = paths[:maxOwnerPaths], true
	}
	owners, err := FileOwners(ctx, env, paths)
	if err != nil {
		return err
	}
	for _, p := range paths {
		now, err := lookAt(ctx, env.FS, strings.TrimPrefix(p, "/"))
		if ctx.Err() != nil {
			return ctx.Err()
		}
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			if namedProgram(p) {
				v.Unread++
			}
		case isProgram(p, now.mode) && now.differs(owners[p], told[p]):
			v.add(ChangedProgram{Path: p, Package: owners[p].Package, SHA256: now.sha256})
		}
	}
	return nil
}

func (v *Verification) add(c ChangedProgram) {
	if len(v.Changed) == MaxChanged {
		v.TooMany = true
		return
	}
	v.Changed = append(v.Changed, c)
}

// differs decides whether what lies there is not what the package brought.
func (c content) differs(o FileOwner, told bool) bool {
	summed := o.MD5 != "" || o.SHA256 != ""
	switch {
	case !c.mode.IsRegular() && summed:
		return true
	case !summed:
		return told // a link of the package that leads elsewhere, or a file in its place
	}
	return !(o.MD5 != "" && o.MD5 == c.md5 || o.SHA256 != "" && o.SHA256 == c.sha256)
}

// verifyOutput runs the tool. Both tools end with 1 for a difference; rpm may end with 0 on a database it cannot read, so its
// complaints decide as well. The output counts also with an error.
func verifyOutput(ctx context.Context, run VerifyTool, name string, args ...string) (out []byte, warning string, err error) {
	out, stderr, code, err := run(ctx, name, args...)
	if ctx.Err() != nil {
		return out, "", ctx.Err()
	}
	complaint, _, _ := strings.Cut(strings.TrimSpace(string(stderr)), "\n")
	switch {
	case err != nil:
		return out, "", &DatabaseError{fmt.Sprintf("%s: %v", name, err)}
	case code != 0 && code != 1 || bytes.Contains(stderr, []byte("error:")):
		return out, "", &DatabaseError{fmt.Sprintf("%s ended with %d: %q", name, code, complaint)}
	}
	return out, complaint, nil
}

// readSuspects reads lines such as "S.5....T.  c /etc/x", "??5??????   /bin/x" and "missing     /bin/x". Configuration,
// documentation and files the package only names are left out, and so is a missing file, unless the tool could not look.
func readSuspects(out []byte) []suspect {
	var list []suspect
	eachLine(out, func(line []byte) {
		status, rest, ok := strings.Cut(string(line), " ")
		rest = strings.TrimLeft(rest, " ")
		if attr, path, cut := strings.Cut(rest, " "); cut && len(attr) == 1 {
			if strings.Contains("cdg", attr) {
				return
			}
			rest = strings.TrimLeft(path, " ")
		}
		if !ok || !strings.HasPrefix(rest, "/") {
			return
		}
		if status == "missing" {
			if path, why, denied := strings.Cut(rest, " ("); denied && strings.HasSuffix(why, ")") {
				list = append(list, suspect{path: path})
			}
			return
		}
		// Size, mode, digest, device, link. The mode also stands for the kind of the file.
		if len(status) < 5 || status[1] != 'M' && status[2] == '.' && status[3] != 'D' && status[4] != 'L' {
			return
		}
		list = append(list, suspect{path: rest, told: status[2] == '5' || status[4] == 'L'})
	})
	return list
}
