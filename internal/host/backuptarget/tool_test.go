package backuptarget

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func mustParse(t *testing.T, kind string, settings ...string) Target {
	t.Helper()
	tg, err := ParseArgs(kind, settings)
	if err != nil {
		t.Fatal(err)
	}
	return tg
}

func TestBorgIsChosenPerTargetOnlyWhereItReachesTheRepository(t *testing.T) {
	for _, tc := range []struct {
		settings []string
		repo     string
	}{
		{[]string{"path=/srv/backup", "tool=borg"}, "/srv/backup"},
		{[]string{"host=" + sftpHost, "user=" + sftpUser, "auth=key", "path=backups/host1", "tool=borg"}, "ssh://" + sftpLogin + ":22/./backups/host1"},
		{[]string{"host=" + sftpHost, "port=23", "user=" + sftpUser, "auth=password", "path=/data", "tool=borg"}, "ssh://" + sftpLogin + ":23/data"},
	} {
		kind := "local"
		if len(tc.settings) > 2 {
			kind = "sftp"
		}
		got := mustParse(t, kind, tc.settings...)
		if got.Program() != ToolBorg || got.Repository() != tc.repo {
			t.Errorf("%v: tool %s, repository %q, want %q", tc.settings, got.Program(), got.Repository(), tc.repo)
		}
		args := got.Args()
		if again, err := ParseArgs(args[0], args[1:]); err != nil || again != got || !slices.Contains(args, "tool=borg") {
			t.Errorf("Args %v reads back as %+v, %v", args, again, err)
		}
	}
	restic := mustParse(t, "local", "path=/srv/backup", "tool=restic")
	if restic.Tool != "" || restic.Program() != ToolRestic || slices.ContainsFunc(restic.Args(), func(a string) bool { return strings.HasPrefix(a, "tool=") }) {
		t.Errorf("restic is not kept as the default: %+v %v", restic, restic.Args())
	}
	for _, tc := range []struct {
		kind     string
		settings []string
		want     string
	}{
		{"s3", []string{"endpoint=https://s3.example.com", "bucket=demo-backups", "tool=borg"}, "needs restic"},
		{"rest", []string{"url=https://rest.example.net/", "tool=borg"}, "needs restic"},
		{"local", []string{"path=/srv/backup", "tool=zfs"}, "restic or borg"},
	} {
		if _, err := ParseArgs(tc.kind, tc.settings); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s %v: %v, want %q", tc.kind, tc.settings, err, tc.want)
		}
	}
}

func TestAListedTargetWithoutAToolStaysWithRestic(t *testing.T) {
	st, err := ParseState([]byte(`{"format":1,"targets":{"disk":{"kind":"local","path":"/srv/a"},"box":{"kind":"local","path":"/srv/b","tool":"borg"}}}`))
	if err != nil || st.Targets["disk"].Program() != ToolRestic || st.Targets["box"].Program() != ToolBorg {
		t.Fatalf("%+v %v", st, err)
	}
	if _, err := ParseState([]byte(`{"format":1,"targets":{"cloud":{"kind":"s3","endpoint":"https://s3.example.com","bucket":"demo-backups","tool":"borg"}}}`)); err == nil {
		t.Error("a list with borg on S3 was read")
	}
	data, _ := st.Marshal()
	if strings.Count(string(data), `"tool"`) != 1 {
		t.Errorf("the tool is written for restic too:\n%s", data)
	}
}

// opWords names each operation of the layer with the word of each tool that tells it.
var opWords = map[string]map[Tool]string{
	"init":       {ToolRestic: "init", ToolBorg: "init"},
	"open":       {ToolRestic: "cat", ToolBorg: "list"},
	"backup":     {ToolRestic: "backup", ToolBorg: "create"},
	"forget":     {ToolRestic: "forget", ToolBorg: "prune"},
	"snapshots":  {ToolRestic: "snapshots", ToolBorg: "list"},
	"check":      {ToolRestic: "check", ToolBorg: "check"},
	"extract":    {ToolRestic: "restore", ToolBorg: "extract"},
	"export-tar": {ToolRestic: "dump", ToolBorg: "export-tar"},
}

func ops(r Repo) map[string][]string {
	return map[string][]string{
		"init": r.Init(), "open": r.Open(), "backup": r.Backup("/run/include", []string{"/srv/scratch"}), "forget": r.Forget(7, 4, 12),
		"snapshots": r.Snapshots(), "check": r.Check(5), "extract": r.Extract("qhost-1", "/restore", "/etc/hosts"),
		"export-tar": r.Export("qhost-1", "/srv/stack", FormatTar),
	}
}

func TestBothToolsOfferTheSameOperationsThroughOneLayer(t *testing.T) {
	for _, tool := range Tools {
		tg := mustParse(t, "local", "path=/srv/backup", "tool="+string(tool))
		r := Repo{Name: "disk", Target: tg, Dir: "/run/credentials/demo.service/", Cache: "/var/cache/demo"}
		for op, argv := range ops(r) {
			word := opWords[op][tool]
			if !slices.Contains(argv, string(tool)) || !strings.Contains(strings.Join(argv, " "), word) {
				t.Errorf("%s %s: %q lacks %s", tool, op, argv, word)
			}
			if strings.Contains(strings.Join(argv, " "), "secret") {
				t.Errorf("%s %s: %q", tool, op, argv)
			}
		}
		if (r.Compact() == nil) != (tool == ToolRestic) {
			t.Errorf("%s: compact %q", tool, r.Compact())
		}
	}
}

func TestEachToolGetsTheArgumentsOfItsOperations(t *testing.T) {
	borg := Repo{Name: "disk", Target: mustParse(t, "local", "path=/srv/backup", "tool=borg"), Dir: "/run/c/", Cache: "/var/cache/demo"}
	restic := Repo{Name: "disk", Target: mustParse(t, "local", "path=/srv/backup"), Dir: "/run/c/", Cache: "/var/cache/demo"}
	for name, tc := range map[string]struct{ got, want []string }{
		"borg create": {borg.Backup("/run/include", []string{"/home/*/.cache"})[4:], []string{"borg", "create", "--json", "--exclude-caches",
			"--patterns-from", "/run/include", "--exclude=sh:/home/*/.cache", "::qhost-{hostname}-{now}"}},
		"borg prune":       {borg.Forget(7, 4, 12)[3:], []string{"borg-prune", "7", "4", "12", "borg"}},
		"borg extract":     {borg.Extract("qhost-1", "/restore", "/etc/hosts"), []string{"env", "--chdir=/restore", "borg", "extract", "::qhost-1", "pp:etc/hosts"}},
		"borg export-tar":  {borg.Export("qhost-1", "/", FormatZip), []string{"borg", "export-tar", "::qhost-1", "-"}},
		"borg read-only":   {Repo{Target: borg.Target, ReadOnly: true}.Check(5), []string{"borg", "--bypass-lock", "check"}},
		"restic extract":   {restic.Extract("0123abcd", "/restore", "/etc/hosts")[7:], []string{"restore", "--verify", "--target", "/restore", "--include", "/etc/hosts", "0123abcd"}},
		"restic export":    {restic.Export("0123abcd", "/srv/stack", FormatTar)[7:], []string{"dump", "--archive", "tar", "0123abcd", "/srv/stack"}},
		"restic read-only": {Repo{Target: restic.Target, ReadOnly: true}.Check(5)[6:], []string{"--no-lock", "check", "--read-data-subset=5%"}},
	} {
		if !slices.Equal(tc.got, tc.want) {
			t.Errorf("%s:\n got  %q\n want %q", name, tc.got, tc.want)
		}
	}
	if borg.Target.DataPercent(5) != 100 || restic.Target.DataPercent(5) != 5 {
		t.Error("the share of the data a check reads is wrong")
	}
}

func TestResticForgetsOnlyTheSnapshotsOfThisHost(t *testing.T) {
	own, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "restic"), []byte("#!/bin/sh\necho \"$*\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	argv := Repo{Name: "disk", Target: mustParse(t, "local", "path=/srv/backup"), Dir: "/run/c/"}.Forget(7, 4, 12)
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Env = append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH"))
	out, err := cmd.CombinedOutput()
	if want := " --keep-monthly 12 --host " + own + "\n"; err != nil || !strings.HasSuffix(string(out), want) {
		t.Errorf("%v: %q lacks %q", err, out, want)
	}
}

func TestBorgPrunesOnlyTheArchivesOfThisHostAndNamesItInItsOldOnes(t *testing.T) {
	own, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	own, _, _ = strings.Cut(own, ".")
	dir := t.TempDir()
	script := `#!/bin/sh
echo "$*" >> "$FAKE/calls"
if [ "$1" = list ]; then echo "` + own + ` qhost-2030-01-02T03:04:05"; echo "other-host qhost-2030-01-03T03:04:05"; fi
`
	if err := os.WriteFile(filepath.Join(dir, "borg"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	argv := Repo{Name: "disk", Target: mustParse(t, "local", "path=/srv/backup", "tool=borg"), Dir: "/run/c/"}.Forget(7, 4, 12)
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Env = append(os.Environ(), "FAKE="+dir, "PATH="+dir+":"+os.Getenv("PATH"))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	calls, _ := os.ReadFile(filepath.Join(dir, "calls"))
	date := "[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*"
	want := "list --glob-archives qhost-" + date + " --format {hostname} {archive}{NL}\n" +
		"rename ::qhost-2030-01-02T03:04:05 qhost-" + own + "-2030-01-02T03:04:05\n" +
		"prune --glob-archives qhost-" + own + "-" + date + " --keep-daily 7 --keep-weekly 4 --keep-monthly 12\n"
	if string(calls) != want {
		t.Errorf("calls:\n%s\nwant:\n%s", calls, want)
	}
}

func TestBorgReadsItsKeyThroughACommandFromTheCredentialFolder(t *testing.T) {
	box := mustParse(t, "sftp", "host="+sftpHost, "user="+sftpUser, "auth=password", "path=backups", "tool=borg")
	got := UnitArgv("box", box, "init", Repo.Init)
	dir := "/run/credentials/qhost-backup-box-init.service/"
	for _, want := range []string{
		"--property=LoadCredentialEncrypted=qhost-backup-box.key:/etc/credstore.encrypted/qhost-backup-box.key",
		"--property=LoadCredentialEncrypted=qhost-backup-box.access:/etc/credstore.encrypted/qhost-backup-box.access",
		"--setenv=BORG_REPO=ssh://" + sftpLogin + ":22/./backups", "--setenv=BORG_PASSCOMMAND=cat " + dir + "qhost-backup-box.key",
		"--setenv=BORG_BASE_DIR=/tmp/borg", "--property=PrivateTmp=yes",
		"--rsh", "sshpass -f " + dir + "qhost-backup-box.access ssh -o PubkeyAuthentication=no -o StrictHostKeyChecking=accept-new",
		"init", "--encryption=repokey",
	} {
		if !slices.Contains(got, want) {
			t.Errorf("%q lacks %q", got, want)
		}
	}
	if i := slices.Index(got, "--"); i < 0 || got[i+1] != "borg" {
		t.Errorf("borg does not run in the unit: %q", got)
	}
	if open := UnitArgv("box", box, "check", Repo.Open); !slices.Contains(open, "--bypass-lock") {
		t.Errorf("the check of the target takes a lock: %q", open)
	}
}
