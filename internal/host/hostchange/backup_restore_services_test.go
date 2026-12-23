package hostchange

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"os"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

// servicesWorld is a dataWorld whose listing holds /etc and the crontabs, with fakes for the packages and programs.
type servicesWorld struct {
	*dataWorld
	// owned are the configuration files of packages here with the content the package gave them.
	owned         map[string]string
	enabled, fail map[string]bool
}

const atSign = "@"

func newServicesWorld(t *testing.T, snapshot map[string]string) *servicesWorld {
	t.Helper()
	w := &servicesWorld{dataWorld: newDataWorld(t), owned: map[string]string{}, enabled: map[string]bool{}, fail: map[string]bool{}}
	w.restored(t)
	w.snapshot = snapshot
	sourceStream = func(_ context.Context, _ []string, line func([]byte) error) error {
		for f := range w.snapshot {
			name, link := strings.CutSuffix(f, "->")
			kind := "file"
			if link {
				kind = "symlink"
			}
			if err := line([]byte(`{"path":"` + name + `","type":"` + kind + `","size":1}`)); err != nil {
				return err
			}
		}
		return nil
	}
	restoreEnv = func() pkgmgr.Env { return pkgmgr.Env{FS: os.DirFS(w.root), Run: w.packages} }
	restoreRun = w.program
	w.write(t, "/etc/passwd", "root:x:0:0::/root:/bin/sh\nsetup:x:1001:1001::/home/setup:/bin/sh\nanna:x:2000:2000::/home/anna:/bin/sh\n")
	w.write(t, "/etc/group", "root:x:0:\ncrontab:x:105:\n")
	return w
}

func (w *servicesWorld) packages(_ context.Context, name string, args ...string) ([]byte, error) {
	p := args[len(args)-1]
	switch {
	case name != "dpkg-query":
		return nil, errors.New("not expected: " + name)
	case args[0] == "-S":
		for f := range w.owned {
			if f == p || strings.HasPrefix(f, p+"/") {
				return []byte("demo-pkg: " + p + "\n"), nil
			}
		}
		return nil, errors.New("no path found matching " + p)
	}
	var out strings.Builder
	for f, content := range w.owned {
		out.WriteString(" " + f + " " + md5Of(content) + "\n")
	}
	return []byte(out.String()), nil
}

func (w *servicesWorld) program(_ context.Context, argv []string) ([]byte, error) {
	line := strings.Join(argv, " ")
	w.ran = append(w.ran, line)
	name := argv[len(argv)-1]
	switch {
	case w.fail[line]:
		return []byte("broken"), errors.New("exit status 1")
	case strings.HasPrefix(line, "systemctl is-enabled"):
		if !w.enabled[name] {
			return nil, errors.New("exit status 1")
		}
	case strings.HasPrefix(line, "systemctl is-failed"):
		return nil, errors.New("exit status 1")
	case strings.HasPrefix(line, "systemctl enable"):
		w.enabled[name] = true
	}
	return nil, nil
}

func (w *servicesWorld) services(t *testing.T, entries ...string) map[string]RestoreOutcome {
	t.Helper()
	plan, err := planBackupRestoreServices(append([]string{"disk", "0123abcd"}, entries...), nil)
	if err != nil {
		t.Fatal(err)
	}
	out, err := runRestoreServicesStep(context.Background(), plan.Commands[0])
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]RestoreOutcome{}
	for _, o := range ParseRestoreOutcomes(out) {
		got[o.ID] = o
	}
	return got
}

func (w *servicesWorld) content(t *testing.T, p string) string {
	t.Helper()
	data, _ := hostFile(p)
	return string(data)
}

func TestRestoreServicesNeverWritesAPartOfTheOldServer(t *testing.T) {
	snapshot := map[string]string{"/etc/systemd/system/qhost.service.d/20-vault-machine-key.conf": "x", "/etc/sysctl.d/10-qhost.conf": "x",
		"/etc/systemd/system/srv-data.mount": "x", "/etc/sysctl.d/90-own.conf": "x", "/etc/ssh/sshd_config": "x", "/etc/ufw/user.rules": "x",
		"/etc/demo-thing/a": "x"}
	for _, p := range lockedSamples {
		snapshot[p] = "old"
	}
	w := newServicesWorld(t, snapshot)
	checks, err := CheckRestoreServices(context.Background(), "disk", "0123abcd")
	if err != nil {
		t.Fatal(err)
	}
	var usable []string
	info := map[string]string{}
	for _, c := range checks {
		if c.Group == ServiceGroupInfo {
			info[c.Path] = c.Problem
		} else {
			usable = append(usable, c.Path)
		}
	}
	if !slices.Equal(usable, []string{"/etc/sysctl.d/90-own.conf"}) {
		t.Errorf("entries: %v", usable)
	}
	if !strings.Contains(info["never-taken-over"], "/etc/fstab") || !strings.Contains(info["other-steps"], "/etc/ssh") ||
		!strings.Contains(info["not-covered"], "/etc/demo-thing") || !strings.Contains(info["not-covered"], "srv-data.mount") {
		t.Errorf("rows: %v", info)
	}
	for _, p := range append(slices.Clone(lockedSamples), "/etc/systemd/system/qhost.service.d/20-vault-machine-key.conf") {
		if _, err := planBackupRestoreServices([]string{"disk", "0123abcd", p}, nil); err == nil {
			t.Errorf("%s is an entry of the step", p)
		}
	}
	before := w.content(t, "/etc/passwd")
	w.services(t, usable...)
	for _, p := range lockedSamples {
		if got := w.content(t, p); got == "old" {
			t.Errorf("%s was written", p)
		}
	}
	if w.content(t, "/etc/passwd") != before {
		t.Error("passwd changed")
	}
}

func TestRestoreServicesEnablesOwnUnits(t *testing.T) {
	template, instance := "/etc/systemd/system/own"+atSign+".service", "own"+atSign+"a.service"
	unit := func(program string) string { return "[Service]\nExecStart=-" + program + " --x\n" }
	entries := []string{"/etc/systemd/system/demo.service", "/etc/systemd/system/gone.service", "/etc/systemd/system/gone.timer",
		template, "/etc/systemd/system/nginx.service", "/etc/systemd/system/off.service"}
	snapshot := map[string]string{entries[0]: unit("/usr/local/bin/demo"), entries[0] + ".d/10.conf": "[Service]\nUser=anna\n",
		entries[1]: unit("/usr/local/bin/gone"), entries[2]: "[Timer]\nOnCalendar=daily\n", template: unit("demo"),
		entries[4] + ".d/10.conf": "[Service]\nNice=1\n", entries[5] + "->": "/dev/null"}
	for _, w := range []string{"multi-user.target.wants/demo.service", "multi-user.target.wants/gone.service",
		"timers.target.wants/gone.timer", "multi-user.target.wants/" + instance, "multi-user.target.wants/nginx.service"} {
		snapshot["/etc/systemd/system/"+w+"->"] = "/etc/systemd/system/x"
	}
	w := newServicesWorld(t, snapshot)
	w.write(t, "/usr/local/bin/demo", "x")
	w.write(t, "/usr/bin/demo", "x")
	got := w.services(t, entries...)
	for p, want := range map[string]string{entries[0]: "demo.service enabled and started", entries[1]: "its program /usr/local/bin/gone is not here",
		entries[2]: "gone.timer stays off", template: instance + " enabled and started", entries[5]: "masked"} {
		if got[p].Status != RestoreApplied || !strings.Contains(got[p].Reason, want) {
			t.Errorf("%s: %+v", p, got[p])
		}
	}
	if len(w.enabled) != 2 || w.enabled["nginx.service"] || w.content(t, entries[4]+".d/10.conf") == "" {
		t.Errorf("enabled: %v", w.enabled)
	}
	if link, err := os.Readlink(path.Join(w.root, entries[5])); err != nil || link != "/dev/null" {
		t.Errorf("mask: %q %v", link, err)
	}
	if _, err := os.Lstat(path.Join(w.root, "/etc/systemd/system/multi-user.target.wants")); err == nil {
		t.Error("the links of enabling were copied")
	}
	w.ran = nil
	for p, o := range w.services(t, entries...) {
		if o.Status != RestorePresent {
			t.Errorf("second run %s: %+v", p, o)
		}
	}
	if slices.ContainsFunc(w.ran, func(l string) bool {
		return strings.HasPrefix(l, "systemctl enable") || strings.HasSuffix(l, "daemon-reload")
	}) {
		t.Errorf("second run: %v", w.ran)
	}
}

func TestRestoreServicesKeepsWhatWasChangedHere(t *testing.T) {
	entries := []string{"/etc/crontab", "/etc/cron.d/pkg", "/etc/cron.d/own", "/etc/sysctl.d/a.conf", "/etc/timezone"}
	w := newServicesWorld(t, map[string]string{entries[0]: "old crontab", entries[1]: "old", entries[2]: "job", entries[3]: "old", entries[4]: "Europe/Berlin\n"})
	w.owned["/etc/crontab"], w.owned["/etc/cron.d/pkg"] = "from the package", "from the package"
	w.write(t, entries[0], "from the package")
	w.write(t, entries[1], "from the package")
	w.write(t, entries[3], "changed here")
	w.write(t, entries[4], "Etc/UTC\n")
	if err := os.MkdirAll(path.Join(w.root, "/etc/cron.d"), 0o755); err != nil {
		t.Fatal(err)
	}
	got := w.services(t, entries...)
	for i, want := range []string{RestoreApplied, RestoreSkipped, RestoreApplied, RestorePresent, RestoreApplied} {
		if got[entries[i]].Status != want {
			t.Errorf("%s: %+v", entries[i], got[entries[i]])
		}
	}
	kept := path.Join(replacedDir, "0123abcd", entries[0])
	if w.content(t, entries[0]) != "old crontab" || w.content(t, kept) != "from the package" || w.content(t, entries[3]) != "changed here" ||
		w.content(t, entries[1]) != "from the package" {
		t.Error("wrong files")
	}
}

func TestRestoreServicesPackagedServiceIsTakenBackWhenItsCheckFails(t *testing.T) {
	snapshot := map[string]string{"/etc/nginx/nginx.conf": "old", "/etc/nginx/conf.d/own.conf": "site", "/etc/postfix/main.cf": "x"}
	w := newServicesWorld(t, snapshot)
	w.owned["/etc/nginx/nginx.conf"] = "shipped"
	w.write(t, "/etc/nginx/nginx.conf", "shipped")
	w.fail["nginx -t"] = true
	got := w.services(t, "/etc/nginx", "/etc/postfix")
	if o := got["/etc/nginx"]; o.Status != RestoreSkipped || !strings.Contains(o.Reason, "taken back") {
		t.Errorf("nginx: %+v", o)
	}
	if o := got["/etc/postfix"]; o.Status != RestoreSkipped || !strings.Contains(o.Reason, "not installed") {
		t.Errorf("postfix: %+v", o)
	}
	if _, err := os.Lstat(path.Join(w.root, "/etc/nginx/conf.d/own.conf")); err == nil || w.content(t, "/etc/nginx/nginx.conf") != "shipped" {
		t.Error("not taken back")
	}
	delete(w.fail, "nginx -t")
	if o := w.services(t, "/etc/nginx")["/etc/nginx"]; o.Status != RestoreApplied || w.content(t, "/etc/nginx/nginx.conf") != "old" {
		t.Errorf("nginx: %+v", o)
	}
}

func TestRestoreServicesMergesRulesHostsAndCrontabs(t *testing.T) {
	spool := "/var/spool/cron/crontabs/"
	snapshot := map[string]string{"/etc/sudoers.d/anna": "User_Alias OPS = anna\nOPS ALL=(ALL) ALL\n", "/etc/sudoers.d/ghost": "anna, ghost ALL=(ALL) ALL\n",
		"/etc/hostname": "oldbox\n",
		"/etc/hosts":    "127.0.0.1 localhost\n127.0.1.1 oldbox\n192.0.2.7 oldbox.example.test oldbox\n10.0.0.5 db.example.test db\n10.0.0.6 taken\n",
		spool + "anna":  "anna job\n", spool + "setup": "old job\n", spool + "nobody-here": "x\n"}
	w := newServicesWorld(t, snapshot)
	w.write(t, "/etc/hosts", "127.0.0.1 localhost\n10.9.9.9 taken\n")
	w.write(t, spool+"setup", "new job\n")
	if err := os.MkdirAll(path.Join(w.root, "/etc/sudoers.d"), 0o755); err != nil {
		t.Fatal(err)
	}
	entries := []string{"/etc/sudoers.d/anna", "/etc/sudoers.d/ghost", "/etc/hosts", spool + "anna", spool + "setup", spool + "nobody-here"}
	got := w.services(t, entries...)
	for i, want := range []string{RestoreApplied, RestoreSkipped, RestoreApplied, RestoreApplied, RestorePresent, RestoreSkipped} {
		if got[entries[i]].Status != want {
			t.Errorf("%s: %+v", entries[i], got[entries[i]])
		}
	}
	if want := "127.0.0.1 localhost\n10.9.9.9 taken\n10.0.0.5\tdb.example.test db\n"; w.content(t, "/etc/hosts") != want {
		t.Errorf("hosts: %q", w.content(t, "/etc/hosts"))
	}
	if w.content(t, spool+"setup") != "new job\n" {
		t.Error("the crontab of the administrator changed")
	}
	if fi, err := os.Stat(path.Join(w.root, spool+"anna")); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("crontab of anna: %v %v", fi, err)
	}
	for p, o := range w.services(t, entries[0], entries[2], entries[3]) {
		if o.Status != RestorePresent {
			t.Errorf("second run %s: %+v", p, o)
		}
	}
}

func md5Of(s string) string {
	sum := md5.Sum([]byte(s))
	return hex.EncodeToString(sum[:])
}

func TestRestoreServicesNamesAHostsFileThatCloudInitManages(t *testing.T) {
	w := newServicesWorld(t, map[string]string{"/etc/hosts": "10.0.0.5 db.example.test\n"})
	for content, want := range map[string]bool{"127.0.0.1 localhost\n": false,
		"# Your system has configured 'manage_etc_hosts' as True.\n127.0.0.1 localhost\n": true} {
		w.write(t, "/etc/hosts", content)
		checks, err := CheckRestoreServices(context.Background(), "disk", "0123abcd")
		if err != nil || len(checks) != 1 || strings.Contains(strings.Join(checks[0].Notes, " "), "cloud-init") != want {
			t.Errorf("%q: %+v, %v", content, checks, err)
		}
	}
}
