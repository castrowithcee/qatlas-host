package backupforeign

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/nofollow"
)

// at keeps "@" out of fixed text, so no test value looks like an address.
const at = "@"

// put writes a file below the fake root.
func put(t *testing.T, root, rel, text string) {
	t.Helper()
	p := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// fakePassword is built at run time so no secret-like text is committed.
func fakePassword() string { return "pw" + strings.Repeat("Zq9", 4) }

func find(t *testing.T, res Result, source string) Finding {
	t.Helper()
	for _, f := range res.Findings {
		if f.Source == source {
			return f
		}
	}
	t.Fatalf("no finding for %s in %+v", source, res.Findings)
	return Finding{}
}

func TestSystemdTimerWithResticIsFoundWithoutSecrets(t *testing.T) {
	root, pw := t.TempDir(), fakePassword()
	put(t, root, "etc/systemd/system/nightly.timer", "[Timer]\nOnCalendar=*-*-* 02:30:00\nPersistent=true\n")
	put(t, root, "etc/systemd/system/nightly.service", "[Service]\nEnvironment=\"RESTIC_PASSWORD="+pw+"\"\nEnvironmentFile=-/etc/restic.env\n"+
		"ExecStart=/usr/bin/restic -r rest:https://backupuser:"+pw+at+"backup.example.invalid:8000/host1 backup /etc\n")
	put(t, root, "var/lib/systemd/timers/stamp-nightly.timer", "")
	// not a backup, and the unit of qhost itself
	put(t, root, "etc/systemd/system/other.timer", "[Timer]\nOnCalendar=daily\n")
	put(t, root, "etc/systemd/system/other.service", "[Service]\nExecStart=/usr/bin/true\n")
	put(t, root, "etc/systemd/system/qhost-backup.timer", "[Timer]\nOnCalendar=daily\n")
	put(t, root, "etc/systemd/system/qhost-backup.service", "[Service]\nExecStart=/usr/bin/restic backup /\n")

	res := Detect(root)
	if len(res.Findings) != 1 {
		t.Fatalf("want one finding, got %+v", res.Findings)
	}
	f := find(t, res, "nightly.timer")
	if f.Tool != "restic" || f.Trigger != TriggerTimer || f.Schedule != "*-*-* 02:30:00" || f.LastRun == "" ||
		f.Repository != "rest:https://backupuser"+at+"backup.example.invalid:8000/host1" {
		t.Errorf("finding: %+v", f)
	}
	if got := strings.Join(f.Credentials, ","); got != "EnvironmentFile /etc/restic.env,RESTIC_PASSWORD" {
		t.Errorf("credentials: %s", got)
	}
	out, _ := json.Marshal(res)
	if strings.Contains(string(out), pw) {
		t.Errorf("the password is in the result: %s", out)
	}
}

func TestSystemdTimerOfAPackageCountsOnlyWhenEnabled(t *testing.T) {
	root := t.TempDir()
	put(t, root, "usr/lib/systemd/system/borgmatic.timer", "[Timer]\nOnCalendar=daily\n")
	put(t, root, "usr/lib/systemd/system/borgmatic.service", "[Service]\nExecStart=/usr/bin/borgmatic --verbosity -1\n")
	if res := Detect(root); len(res.Findings) != 0 {
		t.Fatalf("a timer that is not enabled is no finding: %+v", res.Findings)
	}
	wants := filepath.Join(root, "etc/systemd/system/timers.target.wants")
	if err := os.MkdirAll(wants, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/usr/lib/systemd/system/borgmatic.timer", filepath.Join(wants, "borgmatic.timer")); err != nil {
		t.Fatal(err)
	}
	put(t, root, "etc/borgmatic/config.yaml", "source_directories:\n  - /etc\nrepositories:\n  - path: ssh://user"+at+"store.example.invalid/./repo\n    label: main\nencryption_passphrase: \"x\"\n")
	res := Detect(root)
	if len(res.Findings) != 1 {
		t.Fatalf("findings: %+v", res.Findings)
	}
	f := res.Findings[0]
	if f.Tool != "borgmatic" || f.Repository != "ssh://user"+at+"store.example.invalid/./repo" || f.Schedule != "daily" ||
		strings.Join(f.Credentials, ",") != "" {
		t.Errorf("finding: %+v", f)
	}
}

func TestSystemdTemplateInstanceUsesTheTemplate(t *testing.T) {
	root := t.TempDir()
	put(t, root, "etc/systemd/system/resticprofile-backup"+at+"profile-home.timer", "[Timer]\nOnCalendar=*-*-* 03:00\n")
	put(t, root, "etc/systemd/system/resticprofile-backup"+at+".service", "[Service]\nExecStart=/usr/local/bin/resticprofile --name %i backup\n")
	if f := find(t, Detect(root), "resticprofile-backup"+at+"profile-home.timer"); f.Tool != "resticprofile" {
		t.Errorf("finding: %+v", f)
	}
}

func TestCronSourcesAreFound(t *testing.T) {
	root, pw := t.TempDir(), fakePassword()
	put(t, root, "etc/crontab", "SHELL=/bin/sh\n# 0 1 * * * root restic backup /\n17 * * * * root cd / && run-parts /etc/cron.hourly\n")
	put(t, root, "etc/cron.d/backup", "MAILTO=\"\"\n30 2 * * 1-5 root RESTIC_PASSWORD="+pw+" restic --repo /srv/repo backup /home\n")
	put(t, root, "var/spool/cron/crontabs/root", "@daily borg create ssh://user"+at+"store.example.invalid/./repo::{now} /etc\n")
	put(t, root, "etc/cron.daily/offsite", "#!/bin/sh\nexport BORG_REPO=/mnt/borg\nexport BORG_PASSPHRASE="+pw+"\nborg create ::x /etc\n")
	put(t, root, "etc/cron.daily/offsite.dpkg-old", "restic backup /\n")

	res := Detect(root)
	if len(res.Findings) != 3 {
		t.Fatalf("findings: %+v", res.Findings)
	}
	d := find(t, res, "/etc/cron.d/backup")
	if d.Tool != "restic" || d.Schedule != "30 2 * * 1-5" || d.Repository != "/srv/repo" || strings.Join(d.Credentials, ",") != "RESTIC_PASSWORD" {
		t.Errorf("cron.d: %+v", d)
	}
	r := find(t, res, "/var/spool/cron/crontabs/root")
	if r.Tool != "borg" || r.Schedule != "@daily" || r.Repository != "ssh://user"+at+"store.example.invalid/./repo" {
		t.Errorf("root crontab: %+v", r)
	}
	s := find(t, res, "/etc/cron.daily/offsite")
	if s.Tool != "borg" || s.Repository != "/mnt/borg" || s.Schedule != "@daily" || strings.Join(s.Credentials, ",") != "BORG_PASSPHRASE" {
		t.Errorf("script: %+v", s)
	}
	if out, _ := json.Marshal(res); strings.Contains(string(out), pw) {
		t.Errorf("the password is in the result: %s", out)
	}
}

func TestConfigFilesWithoutATriggerAreFindings(t *testing.T) {
	root := t.TempDir()
	put(t, root, "etc/resticprofile/profiles.toml", "[default]\nrepository = \"s3:s3.example.invalid/bucket\"\npassword-file = \"/etc/rp.pass\"\n[default.backup]\nschedule = \"daily\"\n")
	put(t, root, "etc/borgmatic.d/home.yaml", "location:\n  repositories:\n    - ssh://user"+at+"store.example.invalid/./home\n    - /mnt/second\n")
	res := Detect(root)
	p := find(t, res, "/etc/resticprofile/profiles.toml")
	if p.Tool != "resticprofile" || p.Trigger != TriggerConfigFile || p.Repository != "s3:s3.example.invalid/bucket" || p.Schedule != "daily" ||
		strings.Join(p.Credentials, ",") != "password-file" {
		t.Errorf("profile: %+v", p)
	}
	n := 0
	for _, f := range res.Findings {
		if f.Source == "/etc/borgmatic.d/home.yaml" {
			n++
		}
	}
	if n != 2 {
		t.Errorf("want one finding per repository, got %+v", res.Findings)
	}
}

func TestLinksAreNotFollowed(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	put(t, outside, "evil", "* * * * * root restic backup /\n")
	if err := os.MkdirAll(filepath.Join(root, "etc/cron.d"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "evil"), filepath.Join(root, "etc/cron.d/evil")); err != nil {
		t.Fatal(err)
	}
	if res := Detect(root); len(res.Findings) != 0 {
		t.Fatalf("followed a link: %+v", res.Findings)
	}
}

func TestFindingIDIsStableAndTextIsCleaned(t *testing.T) {
	root := t.TempDir()
	put(t, root, "etc/cron.d/b", "@daily root restic -r /srv/\x1b[31mrepo backup /\n")
	a, b := Detect(root), Detect(root)
	if len(a.Findings) != 1 || a.Findings[0].ID == "" || a.Findings[0].ID != b.Findings[0].ID {
		t.Fatalf("ids: %+v %+v", a.Findings, b.Findings)
	}
	if got := a.Findings[0].Repository; strings.ContainsRune(got, 0x1b) {
		t.Errorf("control character kept: %q", got)
	}
	long := cleanRepo("/" + strings.Repeat("a", 500) + "?token=x")
	if len([]rune(long)) > maxText+3 || strings.Contains(long, "token") {
		t.Errorf("not cut: %d", len(long))
	}
}

func TestPermissionErrorsAreListedAsUnreadable(t *testing.T) {
	d := &detector{unreadable: map[string]bool{}}
	d.note(&nofollow.Error{Op: "open", Path: "/var/spool/cron/crontabs", Err: syscall.EACCES})
	d.note(&nofollow.Error{Op: "open", Path: "/gone", Err: syscall.ENOENT})
	if len(d.unreadable) != 1 || !d.unreadable["/var/spool/cron/crontabs"] {
		t.Errorf("unreadable: %v", d.unreadable)
	}
}

func TestCronLineFindsTheLineOfAFinding(t *testing.T) {
	root := t.TempDir()
	script := "#!/bin/sh\nexport RESTIC_REPOSITORY=/srv/r\nrestic backup /etc\n"
	put(t, root, "etc/cron.daily/backup", script)
	put(t, root, "var/spool/cron/crontabs/root", "0 1 * * * restic -r /srv/r forget\n")
	res := Detect(root)
	for source, want := range map[string]int{"/etc/cron.daily/backup": 2, "/var/spool/cron/crontabs/root": 0} {
		data, _ := os.ReadFile(filepath.Join(root, source))
		if got := CronLine(source, strings.Split(string(data), "\n"), find(t, res, source).ID); got != want {
			t.Errorf("%s: line %d, want %d", source, got, want)
		}
	}
	continued := []string{"restic backup \\", "  /etc"}
	if got := CronLine("/etc/cron.daily/backup", continued, find(t, res, "/etc/cron.daily/backup").ID); got != -1 {
		t.Errorf("a continued line was found at %d", got)
	}
	for p, want := range map[string]bool{"/etc/crontab": true, "/etc/cron.d/restic": true, "/etc/cron.weekly/b": true,
		"/etc/cron.d/a.dpkg-old": false, "/etc/cron.d/../shadow": false, "/etc/passwd": false, "/var/spool/cron/crontabs/demo": false} {
		if IsCronFile(p) != want {
			t.Errorf("IsCronFile(%s) is not %v", p, want)
		}
	}
}
