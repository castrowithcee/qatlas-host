package filecheck

import (
	"compress/gzip"
	"context"
	"crypto/md5" //nolint:gosec // as dpkg does
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

const testConfig = "database_in=file:/elsewhere\ndatabase_out=file:/elsewhere\nFiles = p\n!/usr/cache(/.*)?$\n/etc Files\n/usr Files\n"

// world is an invented Debian host below a temporary root with an AIDE that reads it. Its files belong to the user of the
// test, who stands for root.
type world struct {
	Check
	t    *testing.T
	root string
	now  time.Time
	host Host
	// packages are by name: the version and the files with their content.
	packages map[string]pack
	status   int
	log      strings.Builder
}

type pack struct {
	version string
	files   map[string]string
	script  string
}

func newWorld(t *testing.T) *world {
	w := &world{t: t, root: t.TempDir(), now: time.Now().UTC().Truncate(time.Second), packages: map[string]pack{}}
	w.write("/etc/os-release", "ID=debian\n")
	w.write("/etc/hosts", "one\n")
	w.write("/etc/passwd", "root:x:0:0:root:/root:/bin/sh\nhuman:x:1000:1000::/home/human:/bin/sh\n")
	w.write("/etc/group", "root:x:0:\nsudo:x:27:human\nmail:x:8:\n")
	w.write("/etc/shadow", "root:*:1::::::\nhuman:$y$secret:1::::::\n")
	w.write("/var/lib/dpkg/status", "")
	w.install("demo", pack{"1", map[string]string{"/usr/bin/demo": "demo 1", "/usr/share/demo/data": "data", "/etc/demo.conf": "conf 1"}, ""})
	w.host = Host{Root: w.root, Program: "v1", uid: func(uid int) int { return uid - os.Getuid() }}
	dir := t.TempDir()
	w.Check = Check{Env: pkgmgr.Env{FS: os.DirFS(w.root), Now: func() time.Time { return w.now }}, Aide: w.aide, Config: filepath.Join(dir, "conf"), Dir: dir,
		Group: os.Getgid(), Host: func(time.Time) (Host, error) { return w.host, nil }, Log: &w.log,
		limit: testwait.Scale(time.Minute), poll: time.Millisecond, giveUp: testwait.Scale(time.Minute)}
	w.host.Scripts = func(ctx context.Context, p []string) ([]byte, error) { return pkgmgr.InstallScripts(ctx, w.Env, p) }
	w.config(testConfig)
	return w
}

func (w *world) check(err error) {
	w.t.Helper()
	if err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) config(text string) {
	w.t.Helper()
	w.check(os.WriteFile(w.Config, []byte(text), 0o600))
}

func (w *world) write(p, content string) {
	w.t.Helper()
	w.check(os.MkdirAll(filepath.Dir(w.root+p), 0o755))
	w.check(os.WriteFile(w.root+p, []byte(content), 0o644))
}

func (w *world) link(to, p string) {
	w.t.Helper()
	w.check(os.MkdirAll(filepath.Dir(w.root+p), 0o755))
	w.check(os.Symlink(to, w.root+p))
}

func (w *world) remove(p string) { w.t.Helper(); w.check(os.RemoveAll(w.root + p)) }

// install puts the files of a package on the host, as dpkg does, and removes those that the version before had.
func (w *world) install(name string, p pack) {
	w.t.Helper()
	info := "/var/lib/dpkg/info/" + name
	for f := range w.packages[name].files {
		w.remove(f)
	}
	w.packages[name] = p
	list, sums := "", ""
	for f, content := range p.files {
		for dir := filepath.Dir(f); dir != "/"; dir = filepath.Dir(dir) {
			list += dir + "\n"
		}
		list += f + "\n"
		if to, ok := strings.CutPrefix(content, "-> "); ok {
			w.link(to, f)
			continue
		}
		w.write(f, content)
		sums += fmt.Sprintf("%x  %s\n", md5.Sum([]byte(content)), strings.TrimPrefix(f, "/")) //nolint:gosec // as dpkg does
	}
	w.write(info+".list", list)
	w.write(info+".md5sums", sums)
	w.write(info+".postinst", p.script)
	w.writeStatus()
}

func (w *world) uninstall(name string) {
	for f := range w.packages[name].files {
		w.remove(f)
	}
	delete(w.packages, name)
	for _, s := range []string{".list", ".md5sums", ".postinst"} {
		w.remove("/var/lib/dpkg/info/" + name + s)
	}
	w.writeStatus()
}

func (w *world) writeStatus() {
	status := ""
	for n, p := range w.packages {
		status += "Package: " + n + "\nStatus: install ok installed\nArchitecture: amd64\nVersion: " + p.version + "\n\n"
	}
	w.write("/var/lib/dpkg/status", status)
}

// aide is an AIDE for configurations as testConfig.
func (w *world) aide(_ context.Context, config []byte) ([]byte, error) {
	var out string
	var roots []string
	var not []*regexp.Regexp
	for line := range strings.Lines(string(config)) {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "database_out=file:"):
			out = strings.TrimPrefix(line, "database_out=file:")
		case strings.HasPrefix(line, "!"):
			not = append(not, regexp.MustCompile("^"+line[1:]))
		case strings.HasPrefix(line, "/"):
			roots = append(roots, strings.Fields(line)[0])
		}
	}
	seen := map[string]bool{}
	text := "@@begin_db\n# made\n@@db_spec name lname perm uid gid inode attr sha256 \n"
	for _, r := range roots {
		err := filepath.WalkDir(w.root+r, func(p string, _ fs.DirEntry, err error) error {
			name := strings.TrimPrefix(p, w.root)
			if seen[name] || err != nil || slices.ContainsFunc(not, func(re *regexp.Regexp) bool { return re.MatchString(name) }) {
				return nil
			}
			seen[name] = true
			text += aideLine(p, name) + "\n"
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return nil, writeGzip(out, text+"@@end_db\n")
}

func writeGzip(p, text string) error {
	f, err := os.Create(p)
	if err != nil {
		return err
	}
	z := gzip.NewWriter(f)
	_, err = io.WriteString(z, text)
	return errors.Join(err, z.Close(), f.Close())
}

// encoded is a name as AIDE writes it.
func encoded(s string) string {
	var b strings.Builder
	for _, c := range []byte(s) {
		if c > ' ' && c < 0x7f && c != '%' && c != '#' && c != '@' {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func aideLine(p, name string) string {
	var st unix.Stat_t
	if err := unix.Lstat(p, &st); err != nil {
		panic(err)
	}
	link, sum := "0", "0"
	switch st.Mode & unix.S_IFMT {
	case unix.S_IFLNK:
		to, _ := os.Readlink(p)
		if link = encoded(to); strings.HasPrefix(to, "0") {
			link = "0" + link
		}
	case unix.S_IFREG:
		data, _ := os.ReadFile(p)
		s := sha256.Sum256(data)
		sum = base64.StdEncoding.EncodeToString(s[:])
	}
	return fmt.Sprintf("%s %s %o %d %d %d 123 %s", encoded(name), link, st.Mode, st.Uid-uint32(os.Getuid()), st.Gid, st.Ino, sum)
}

// run makes a run a day later and returns its result.
func (w *world) run() Report {
	w.t.Helper()
	w.now = w.now.Add(24 * time.Hour)
	if err := w.Run(context.Background()); err != nil {
		w.t.Fatalf("run: %v\n%s", err, w.log.String())
	}
	return w.result()
}

func (w *world) result() Report {
	w.t.Helper()
	r, ok, err := Read(filepath.Join(w.Dir, "result.json"), w.now)
	if err != nil || !ok {
		w.t.Fatalf("result: %v, %v", ok, err)
	}
	return r
}

// open lists the open changes, a group a line.
func open(r Report) string {
	var out []string
	for _, g := range r.Groups {
		line := fmt.Sprintf("%s %s %d", g.Folder, g.Kind, g.Count)
		for _, f := range g.Files {
			line += " " + strings.TrimPrefix(f.Path, strings.TrimSuffix(g.Folder, "/")+"/")
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

// expect makes a run and compares what is open.
func (w *world) expect(want ...string) Report {
	w.t.Helper()
	r := w.run()
	if got := open(r); got != strings.Join(want, "\n") || r.Outcome != Complete {
		w.t.Fatalf("%s %s, open\n%s\nwant\n%s\n%s", r.Outcome, r.Reason, got, strings.Join(want, "\n"), w.log.String())
	}
	return r
}
