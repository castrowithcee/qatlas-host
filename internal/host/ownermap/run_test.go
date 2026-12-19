package ownermap

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/idmap"
)

// nestedRoot is the first argument of the test program that plays root of a host.
const nestedRoot = "nested-root"

// TestMain lets the test program be the process that Run starts, and root of a host made of a user namespace.
func TestMain(m *testing.M) {
	var err error
	switch {
	case len(os.Args) > 4 && os.Args[1] == HelperCommand[0] && os.Args[2] == HelperCommand[1]:
		err = Serve(os.Args[3], os.Args[5:], os.Stdin)
	case len(os.Args) == 3 && os.Args[1] == nestedRoot:
		err = moveAsRoot(os.Args[2])
	default:
		os.Exit(m.Run())
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// asRoot runs the command as root of a host. The sub IDs of the person who runs the test give a namespace in which the
// test is root and other users exist.
func asRoot(args ...string) ([]byte, error) {
	if os.Getuid() != 0 {
		args = append([]string{"unshare", "--user", "--map-auto", "--map-root-user", "--"}, args...)
	}
	return exec.Command(args[0], args[1:]...).CombinedOutput()
}

// TestRunWritesOnlyWhatTheRangeHolds is skipped where the system lets nobody but root make such a namespace.
func TestRunWritesOnlyWhatTheRangeHolds(t *testing.T) {
	if out, err := asRoot("chown", "6033:6033", t.TempDir()); err != nil {
		t.Skipf("no user namespace with several users here: %v: %s", err, out)
	}
	dir, err := os.MkdirTemp("", "ownermap")
	if err != nil {
		t.Fatal(err)
	}
	// The files belong to users only the namespace knows, so root of it removes them.
	t.Cleanup(func() { _, _ = asRoot("rm", "-rf", "--", dir) })
	exe, err := os.ReadFile("/proc/self/exe")
	if err != nil {
		t.Fatal(err)
	}
	program := filepath.Join(dir, "program")
	if err := errors.Join(os.WriteFile(program, exe, 0o755), os.Chmod(dir, 0o755)); err != nil {
		t.Fatal(err)
	}
	if out, err := asRoot(program, nestedRoot, dir); err != nil {
		t.Errorf("%v: %s", err, out)
	}
}

func ownerOf(name string) string {
	info, err := os.Lstat(name)
	if err != nil {
		return err.Error()
	}
	st := info.Sys().(*syscall.Stat_t)
	return fmt.Sprintf("%d:%d", st.Uid, st.Gid)
}

// moveAsRoot moves a folder from an engine with the range 5000, 6000... to one with the range 1000, 2000... and then
// tries what the engine has no right to.
func moveAsRoot(dir string) error {
	ids := func(arg string) idmap.Map { m, _ := idmap.ParseArg(arg); return m }
	old, here := ids("0:5000:1,1:6000:1000"), ids("0:1000:1,1:2000:1000")
	s := Shift{From: Namespace{UID: old, GID: old}, To: Namespace{UID: here, GID: here}}
	src, home, root := filepath.Join(dir, "stage", "data"), filepath.Join(dir, "home"), filepath.Join(dir, "root")
	db := filepath.Join(src, "db")
	err := errors.Join(os.MkdirAll(src, 0o700), os.Mkdir(home, 0o700), os.Mkdir(root, 0o755), os.WriteFile(db, []byte("rows"), 0o600),
		os.WriteFile(filepath.Join(root, "keep"), []byte("keep"), 0o600), os.Lchown(home, 1000, 1000), os.Lchown(src, 5000, 5000), os.Lchown(db, 6032, 6032),
		syscall.Setxattr(db, xattrACLAccess, namedACL(6099, 5000), 0))
	if err != nil {
		return err
	}
	ctx, dest := context.Background(), filepath.Join(home, "shop", "data")
	if err := errors.Join(s.CheckTrees(ctx, []Tree{{Dir: src, Name: "data"}}), Run(ctx, s.To, JobCheck, []string{dest}, nil)); err != nil {
		return err
	}
	if err := Run(ctx, s.To, JobPlace, []string{dest}, func(w io.Writer) error { return s.Write(ctx, w, src) }); err != nil {
		return err
	}
	for name, want := range map[string]string{"": "1000:1000", "db": "2032:2032", "..": "1000:1000"} {
		if got := ownerOf(filepath.Join(dest, name)); got != want {
			return fmt.Errorf("%q belongs to %s, want %s", name, got, want)
		}
	}
	if x, err := readXattrs(filepath.Join(dest, "db")); err != nil || !bytes.Equal(x[xattrACLAccess], namedACL(2099, 1000)) {
		return fmt.Errorf("ACL %x, %v", x, err)
	}
	return tryTooMuch(ctx, s.To, dest, root)
}

// tryTooMuch asks for an owner outside the range and for changes in a folder of root, and ends a stream early.
func tryTooMuch(ctx context.Context, to Namespace, dest, root string) error {
	foreign := func(w io.Writer) error {
		tw := tar.NewWriter(w)
		return errors.Join(tw.WriteHeader(&tar.Header{Typeflag: tar.TypeSymlink, Name: "x", Linkname: "y", Uid: 5000, Gid: 0}), tw.Close())
	}
	if err := Run(ctx, to, JobPlace, []string{dest}, foreign); err == nil {
		return errors.New("an owner outside the range was set")
	}
	for _, job := range []string{JobPlace, JobClear, JobCheck} {
		if err := Run(ctx, to, job, []string{root}, nil); err == nil {
			return fmt.Errorf("the step %s worked on a folder of root", job)
		}
	}
	if b, err := os.ReadFile(filepath.Join(root, "keep")); err != nil || string(b) != "keep" {
		return fmt.Errorf("the folder of root changed: %v", err)
	}
	// A stream that ends early must not count as whole.
	err := Run(ctx, to, JobPlace, []string{dest}, func(io.Writer) error { return errors.New("broken source") })
	if err == nil || !strings.Contains(err.Error(), "broken source") {
		return fmt.Errorf("a broken source: %v", err)
	}
	if err := Run(ctx, to, JobClear, []string{dest}, nil); err != nil {
		return err
	}
	if _, err := os.Lstat(dest); !os.IsNotExist(err) {
		return fmt.Errorf("the folder is still there: %v", err)
	}
	return nil
}
