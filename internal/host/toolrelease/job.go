package toolrelease

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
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
	"time"

	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// The jobs that Serve does.
const (
	jobLook    = "look"
	jobInstall = "install"
	jobRemove  = "remove"
)

// Request is a job on the files of a tool at one target. It goes to the process of the user as one line of JSON; the
// verified archive follows it for an install.
type Request struct {
	Job     string `json:"job"`
	Home    string `json:"home,omitempty"`
	Prefix  string `json:"prefix"`
	Program string `json:"program"`
	Unit    string `json:"unit,omitempty"`
	// Entries are the files of the tool, see Entries.
	Entries []string `json:"entries"`
	// Sums are the files that a removal takes away, each only while it has this SHA-256.
	Sums map[string]string `json:"sums,omitempty"`
	// Folders are the folders that a removal takes away when they are empty.
	Folders []string `json:"folders,omitempty"`
}

// Report is what is there of the tool.
type Report struct {
	// Files are the files that are there, by entry: the SHA-256, or empty for something that is no regular file, such as
	// a link.
	Files map[string]string `json:"files,omitempty"`
	// Missing are the folders of the files that are not there.
	Missing []string `json:"missing,omitempty"`
	// Unit says that the service of the tool is set up.
	Unit bool `json:"unit,omitempty"`
	// Version is what the program answers; empty when it does not answer as the tool.
	Version string `json:"version,omitempty"`
}

// Serve does the job with the rights of this process and reports what is there afterwards.
func Serve(ctx context.Context, r Request, archive io.Reader) (Report, error) {
	if !path.IsAbs(r.Prefix) || len(r.Entries) == 0 {
		return Report{}, errors.New("the request names no place")
	}
	if r.Home != "" {
		if err := ownHome(r.Home); err != nil {
			return Report{}, err
		}
	}
	switch r.Job {
	case jobLook:
	case jobInstall:
		data, err := io.ReadAll(io.LimitReader(archive, maxFile))
		if err != nil {
			return Report{}, err
		}
		files, err := unpack(data, r.Entries)
		if err != nil {
			return Report{}, err
		}
		if err := r.install(files); err != nil {
			return Report{}, err
		}
	case jobRemove:
		if err := r.remove(); err != nil {
			return Report{}, err
		}
	default:
		return Report{}, fmt.Errorf("unknown job %q", r.Job)
	}
	return r.look(ctx)
}

// ownHome refuses a home that is not the user's own, such as a shared or a system folder set by mistake.
func ownHome(home string) error {
	info, err := os.Stat(home)
	if err != nil {
		return fmt.Errorf("the home folder: %w", err)
	}
	if st, ok := info.Sys().(*syscall.Stat_t); !ok || !info.IsDir() || int(st.Uid) != os.Geteuid() {
		return fmt.Errorf("the home folder %s does not belong to its user", home)
	}
	return nil
}

func (r Request) look(ctx context.Context) (Report, error) {
	out := Report{Files: map[string]string{}}
	for _, dir := range folders(r.Prefix) {
		if there, err := exists(dir); err != nil {
			return Report{}, err
		} else if !there {
			out.Missing = append(out.Missing, dir)
		}
	}
	for _, e := range r.Entries {
		s, there, err := fileSum(path.Join(r.Prefix, e))
		if err != nil {
			return Report{}, err
		}
		if there {
			out.Files[e] = s
		}
	}
	if r.Unit != "" && r.Home != "" {
		// shortcut: a user whose own XDG_CONFIG_HOME puts the units elsewhere, read it from the user manager once one has it.
		units := path.Join(r.Home, ".config/systemd/user")
		for _, p := range []string{path.Join(units, r.Unit), path.Join(units, "default.target.wants", r.Unit)} {
			there, err := exists(p)
			if err != nil {
				return Report{}, err
			}
			out.Unit = out.Unit || there
		}
	}
	if out.Files["bin/"+r.Program] != "" {
		out.Version = r.askVersion(ctx)
	}
	return out, nil
}

func exists(p string) (bool, error) {
	_, err := os.Lstat(p)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// fileSum is the SHA-256 of a file; it is empty for what is there but no regular file.
func fileSum(p string) (string, bool, error) {
	info, err := os.Lstat(p)
	if errors.Is(err, fs.ErrNotExist) {
		return "", false, nil
	}
	if err != nil || !info.Mode().IsRegular() {
		return "", err == nil, err
	}
	f, err := os.OpenFile(p, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return "", false, err
	}
	defer f.Close()
	h := sha256.New()
	if n, err := io.Copy(h, io.LimitReader(f, maxFile+1)); err != nil || n > maxFile {
		return "", err == nil, err
	}
	return hex.EncodeToString(h.Sum(nil)), true, nil
}

// staged is the name under which a file is written before it gets its own.
func staged(p string) string { return path.Join(path.Dir(p), "."+path.Base(p)+".qhost-new") }

// install leaves a file that is there as it is; the caller compares the report with what it wanted.
func (r Request) install(files map[string][]byte) error {
	for _, dir := range folders(r.Prefix) {
		err := os.Mkdir(dir, 0o755)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err == nil {
			err = os.Chmod(dir, 0o755) // whatever the umask is
		}
		if err != nil {
			return err
		}
	}
	for _, e := range r.Entries {
		mode := os.FileMode(0o644)
		if e == "bin/"+r.Program {
			mode = 0o755
		}
		err := place(path.Join(r.Prefix, e), files[e], mode)
		if err != nil && !errors.Is(err, fs.ErrExist) {
			return err
		}
	}
	return nil
}

// place writes a new file in one step and never over one that is there.
func place(p string, body []byte, mode os.FileMode) error {
	tmp := staged(p)
	if err := os.Remove(tmp); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL|unix.O_NOFOLLOW, 0o600)
	if err != nil {
		return err
	}
	defer os.Remove(tmp)
	_, err = f.Write(body)
	if err := errors.Join(err, f.Chmod(mode), f.Sync(), f.Close()); err != nil {
		return err
	}
	return os.Link(tmp, p) // unlike a rename it fails when p is there
}

func (r Request) remove() error {
	for _, e := range slices.Backward(r.Entries) {
		p := path.Join(r.Prefix, e)
		if err := os.Remove(staged(p)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		want, wanted := r.Sums[e]
		if !wanted {
			continue
		}
		now, there, err := fileSum(p)
		if err != nil {
			return err
		}
		if there && (now == "" || now != want) {
			return fmt.Errorf("%s changed meanwhile and is not removed", p)
		}
		if there {
			if err := os.Remove(p); err != nil {
				return err
			}
		}
	}
	for _, dir := range slices.Backward(folders(r.Prefix)) {
		if slices.Contains(r.Folders, dir) {
			_ = os.Remove(dir) // one that somebody uses meanwhile is not empty and stays
		}
	}
	return nil
}

const (
	versionTimeout = 10 * time.Second
	versionBytes   = 256
)

// CheckoutVersion is what a program built from a checkout answers as its version.
const CheckoutVersion = "dev"

func validVersion(v string) bool { return IsRelease(v) || v == CheckoutVersion }

// askVersion runs "<program> version" and returns the version of the answer "<program> <version>", else nothing. The
// program can be changed by its user, so root runs only one that nobody else can write.
func (r Request) askVersion(ctx context.Context) string {
	p := path.Join(r.Prefix, "bin", r.Program)
	if info, err := os.Lstat(p); err != nil || os.Geteuid() == 0 && !rootOnly(info) {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, versionTimeout)
	defer cancel()
	for try := time.Duration(0); try < 5; try++ {
		out := &limited{max: versionBytes}
		cmd := command(ctx, p, "version")
		cmd.Env, cmd.Stdout = environment(r.Home), out
		err := cmd.Run()
		if errors.Is(err, syscall.ETXTBSY) { // the program is just being replaced
			time.Sleep((try + 1) * 50 * time.Millisecond)
			continue
		}
		line, _, _ := strings.Cut(string(out.data), "\n")
		if v, ok := strings.CutPrefix(line, r.Program+" "); err == nil && ok && validVersion(v) {
			return v
		}
		return ""
	}
	return ""
}

func rootOnly(info fs.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && st.Uid == 0 && info.Mode().Perm()&0o022 == 0
}

// command is a program in a session of its own, away from the terminal of the person; it ends with everything it started
// when the context does.
func command(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir, cmd.WaitDelay = "/", time.Second
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	return cmd
}

func environment(home string) []string {
	if home == "" {
		home = "/"
	}
	return []string{"PATH=/usr/local/bin:/usr/bin:/bin", "LC_ALL=C", "HOME=" + home}
}

// limited keeps the start of an output and drops the rest.
type limited struct {
	data []byte
	max  int
}

func (l *limited) Write(p []byte) (int, error) {
	l.data = append(l.data, p[:min(l.max-len(l.data), len(p))]...)
	return len(p), nil
}

func request(job string, t Target, rel recipe.Release) Request {
	return Request{Job: job, Home: t.Home, Prefix: t.Prefix, Program: rel.Program, Unit: rel.Unit, Entries: Entries(rel)}
}

// checked is the report of a process of the user, who can make it say anything: what has another form is refused.
func (r Request) checked(rep Report) (Report, error) {
	bad := rep.Version != "" && !validVersion(rep.Version)
	for _, dir := range rep.Missing {
		bad = bad || !slices.Contains(folders(r.Prefix), dir)
	}
	for e, s := range rep.Files {
		raw, err := hex.DecodeString(s)
		bad = bad || !slices.Contains(r.Entries, e) || err != nil || len(raw) != 0 && len(raw) != sha256.Size
	}
	if bad {
		return Report{}, errors.New("the process of the user gave an answer that is not valid")
	}
	return rep, nil
}
