package dbdump

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// secret is an invented password with the characters a script could mangle.
const secret = `invented-s3cret "q" \b'x $HOME`

// stubs stand in for the dump tools of the images: each records its arguments in $REC/argv and what it received
// besides them in $REC/seen, and prints a dump.
var stubs = map[string]string{
	"pg_dumpall":   `printf 'user=%s password=%s\n' "$PGUSER" "$PGPASSWORD" >> "$REC/seen"; echo "-- pg dump"`,
	"mariadb-dump": `printf 'password=%s\n' "$MYSQL_PWD" >> "$REC/seen"; echo "-- mariadb dump"`,
	"mongodump":    `while [ $# -gt 0 ]; do if [ "$1" = --config ]; then cat "$2" >> "$REC/seen"; fi; shift; done; echo "mongo archive"`,
	"redis-cli": `printf 'auth=%s\n' "$REDISCLI_AUTH" >> "$REC/seen"
case "$1" in
LASTSAVE) cat "$REC/lastsave" 2>/dev/null || echo 100;;
BGSAVE) echo 101 > "$REC/lastsave"; echo "Background saving started";;
INFO) printf 'rdb_bgsave_in_progress:0\r\nrdb_last_bgsave_status:ok\r\n';;
CONFIG) if [ "$3" = dir ]; then printf 'dir\n%s\n' "$REC"; else printf 'dbfilename\ndump.rdb\n'; fi;;
esac`,
}

// runScript runs the command of kind as the container would, with env as the environment of the container and
// the stubs of tools, and answers its output, the arguments the stubs got and what else they received.
func runScript(t *testing.T, kind Kind, tools []string, env ...string) (out, argv, seen string) {
	t.Helper()
	rec, bin := t.TempDir(), t.TempDir()
	for _, tool := range tools {
		body := "#!/bin/sh\nprintf '%s\\n' \"$0\" \"$@\" >> \"$REC/argv\"\n" + stubs[strings.Replace(tool, "mysqldump", "mariadb-dump", 1)] + "\n"
		if err := os.WriteFile(filepath.Join(bin, tool), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// Only the tools a container has besides the stubs, so no dump tool of the host is found.
	for _, tool := range []string{"cat", "sed", "mktemp", "rm", "sleep"} {
		p, err := exec.LookPath(tool)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(p, filepath.Join(bin, tool)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(rec, "dump.rdb"), []byte("REDIS0011"), 0o600); err != nil {
		t.Fatal(err)
	}
	argvOf := Command(kind)
	cmd := exec.Command(argvOf[0], argvOf[1:]...)
	cmd.Env = append([]string{"PATH=" + bin, "REC=" + rec}, env...)
	got, err := cmd.Output()
	if err != nil {
		t.Fatalf("%s: %v", kind, err)
	}
	read := func(name string) string { b, _ := os.ReadFile(filepath.Join(rec, name)); return string(b) }
	return string(got), read("argv"), read("seen")
}

func TestScriptsTakeTheCredentialsFromTheEnvironmentAndNeverPassThemAsArguments(t *testing.T) {
	passwordFile := filepath.Join(t.TempDir(), "root-password")
	if err := os.WriteFile(passwordFile, []byte(secret), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		kind       Kind
		tools, env []string
		out, seen  string
	}{
		"postgres": {PostgreSQL, []string{"pg_dumpall"}, []string{"POSTGRES_USER=demo", "POSTGRES_PASSWORD=" + secret},
			"-- pg dump\n", "user=demo password=" + secret + "\n"},
		"bitnami postgresql": {PostgreSQL, []string{"pg_dumpall"}, []string{"POSTGRESQL_PASSWORD=" + secret},
			"-- pg dump\n", "user=postgres password=" + secret + "\n"},
		"mariadb from a file": {MariaDB, []string{"mariadb-dump", "mysqldump"}, []string{"MARIADB_ROOT_PASSWORD_FILE=" + passwordFile},
			"-- mariadb dump\n", "password=" + secret + "\n"},
		"mysql": {MySQL, []string{"mysqldump"}, []string{"MYSQL_ROOT_PASSWORD=" + secret},
			"-- mariadb dump\n", "password=" + secret + "\n"},
		"mongo": {MongoDB, []string{"mongodump"}, []string{"MONGO_INITDB_ROOT_USERNAME=root", "MONGO_INITDB_ROOT_PASSWORD=" + secret},
			"mongo archive\n", `password: "invented-s3cret \"q\" \\b'x $HOME"`},
		"redis": {Redis, []string{"redis-cli"}, []string{"REDIS_PASSWORD=" + secret}, "REDIS0011", "auth=" + secret + "\n"},
	} {
		out, argv, seen := runScript(t, tc.kind, tc.tools, tc.env...)
		if out != tc.out {
			t.Errorf("%s: dump %q, want %q", name, out, tc.out)
		}
		if !strings.Contains(seen, tc.seen) {
			t.Errorf("%s: the tool did not get the password from the environment: %q", name, seen)
		}
		if argv == "" || strings.Contains(argv, "s3cret") {
			t.Errorf("%s: a password is an argument of a tool:\n%s", name, argv)
		}
		for _, arg := range Command(tc.kind) {
			if strings.Contains(arg, "s3cret") {
				t.Errorf("%s: the command holds a password", name)
			}
		}
	}
}

func TestScriptsUseTheToolOfTheImage(t *testing.T) {
	_, argv, _ := runScript(t, MariaDB, []string{"mysqldump"})
	if !strings.Contains(argv, "/mysqldump\n--user=root\n--all-databases\n--single-transaction\n") {
		t.Errorf("an image without mariadb-dump does not dump with mysqldump:\n%s", argv)
	}
	_, argv, _ = runScript(t, PostgreSQL, []string{"pg_dumpall"})
	if strings.Count(argv, "\n") != 1 {
		t.Errorf("pg_dumpall got arguments:\n%s", argv)
	}
	_, argv, seen := runScript(t, MongoDB, []string{"mongodump"})
	if !strings.HasSuffix(argv, "/mongodump\n--archive\n--quiet\n") || seen != "" {
		t.Errorf("a mongo without users is not dumped plainly:\n%s", argv)
	}
	_, argv, _ = runScript(t, Redis, []string{"redis-cli"})
	if !strings.Contains(argv, "\nBGSAVE\n") {
		t.Errorf("redis was not asked to save:\n%s", argv)
	}
}

func TestCommandIsAConstantScriptForEveryKind(t *testing.T) {
	for _, k := range []Kind{PostgreSQL, MariaDB, MySQL, MongoDB, Redis} {
		c := Command(k)
		if len(c) != 4 || c[0] != "sh" || c[1] != "-c" || c[3] != "qhost-dump" {
			t.Errorf("%s: command %q", k, c)
		}
		if FileName("db", k) == "db" {
			t.Errorf("%s has no file extension", k)
		}
	}
	if Command("unknown") != nil {
		t.Error("an unknown kind has a command")
	}
}
