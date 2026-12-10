package dbdump

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// loadStubs stand in for the client tools of the images: each records its arguments in $REC/argv, what it received
// besides them in $REC/seen and its standard input, after a line naming it, in $REC/in.
var loadStubs = map[string]string{
	"pg_isready": `exit 0`,
	"psql": `printf 'user=%s password=%s\n' "$PGUSER" "$PGPASSWORD" >> "$REC/seen"
case " $* " in
*" -c "*SELECT*pg_database*) echo 'DROP DATABASE "demo";';;
*" -c "*SELECT*) echo 'DROP SCHEMA "public" CASCADE;';;
*" -c "*) ;;
*) echo "== psql" >> "$REC/in"; cat >> "$REC/in"; cat "$REC/errors" >&2 2>/dev/null || true;;
esac`,
	"mariadb": `printf 'password=%s\n' "$MYSQL_PWD" >> "$REC/seen"
case " $* " in *" -e "*) ;; *) echo "== mariadb" >> "$REC/in"; cat >> "$REC/in";; esac`,
	"mongosh": `exit 0`,
	"mongorestore": `while [ $# -gt 0 ]; do if [ "$1" = --config ]; then cat "$2" >> "$REC/seen"; fi; shift; done
echo "== mongorestore" >> "$REC/in"; cat >> "$REC/in"`,
	"redis-cli": `printf 'auth=%s\n' "$REDISCLI_AUTH" >> "$REC/seen"
case "$1 $3" in
"CONFIG appendonly") printf 'appendonly\n%s\n' "$(cat "$REC/appendonly" 2>/dev/null || echo no)";;
"CONFIG dir") printf 'dir\n%s\n' "$REC";;
"CONFIG dbfilename") printf 'dbfilename\ndump.rdb\n';;
"SHUTDOWN "*) echo "== shutdown" >> "$REC/in";;
esac`,
}

// runLoad runs the load command of kind as the container would, with the dump on its standard input, env as the
// environment of the container and the stubs of tools. It answers the error, the arguments the stubs got, what
// else they received and their inputs; rec is the record folder, which a test may fill first through prepare.
func runLoad(t *testing.T, kind Kind, tools []string, prepare func(rec string), env ...string) (argv, seen, in, rec string, err error) {
	t.Helper()
	rec, bin := t.TempDir(), t.TempDir()
	for _, tool := range tools {
		body := "#!/bin/sh\nprintf '%s\\n' \"$0\" \"$@\" >> \"$REC/argv\"\n" + loadStubs[tool] + "\n"
		if err := os.WriteFile(filepath.Join(bin, tool), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, tool := range []string{"sh", "cat", "sed", "mktemp", "rm", "sleep", "grep", "head", "mv"} {
		p, err := exec.LookPath(tool)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(p, filepath.Join(bin, tool)); err != nil {
			t.Fatal(err)
		}
	}
	if prepare != nil {
		prepare(rec)
	}
	argvOf := LoadCommand(kind)
	cmd := exec.Command(argvOf[0], argvOf[1:]...)
	cmd.Env = append([]string{"PATH=" + bin, "REC=" + rec}, env...)
	cmd.Stdin = strings.NewReader("-- the dump\n")
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err = cmd.Run(); err != nil {
		err = fmt.Errorf("%w: %s", err, stderr.String())
	}
	read := func(name string) string { b, _ := os.ReadFile(filepath.Join(rec, name)); return string(b) }
	return read("argv"), read("seen"), read("in"), rec, err
}

func TestLoadScriptsReadTheDumpWithTheCredentialsOfTheEnvironmentOnly(t *testing.T) {
	for name, tc := range map[string]struct {
		kind       Kind
		tools, env []string
		in, seen   string
	}{
		"postgres": {PostgreSQL, []string{"pg_isready", "psql"}, []string{"POSTGRES_USER=demo", "POSTGRES_PASSWORD=" + secret},
			"== psql\n-- the dump\n", "user=demo password=" + secret + "\n"},
		"mariadb": {MariaDB, []string{"mariadb"}, []string{"MARIADB_ROOT_PASSWORD=" + secret}, "== mariadb\n-- the dump\n", "password=" + secret + "\n"},
		"mongo": {MongoDB, []string{"mongosh", "mongorestore"}, []string{"MONGO_INITDB_ROOT_USERNAME=root", "MONGO_INITDB_ROOT_PASSWORD=" + secret},
			"== mongorestore\n-- the dump\n", `password: "invented-s3cret \"q\" \\b'x $HOME"`},
		"redis": {Redis, []string{"redis-cli"}, []string{"REDIS_PASSWORD=" + secret}, "== shutdown\n", "auth=" + secret + "\n"},
	} {
		argv, seen, in, _, err := runLoad(t, tc.kind, tc.tools, nil, tc.env...)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if !strings.HasSuffix(in, tc.in) {
			t.Errorf("%s: the tool read %q, want it to end with %q", name, in, tc.in)
		}
		if !strings.Contains(seen, tc.seen) {
			t.Errorf("%s: the tool did not get the password from the environment: %q", name, seen)
		}
		if strings.Contains(argv, "s3cret") {
			t.Errorf("%s: a password is an argument of a tool:\n%s", name, argv)
		}
		for _, arg := range LoadCommand(tc.kind) {
			if strings.Contains(arg, "s3cret") {
				t.Errorf("%s: the command holds a password", name)
			}
		}
	}
}

func TestPostgresDropsTheDatabasesAndSchemasBeforeTheDumpAndPassesOverExistingRoles(t *testing.T) {
	errorsOf := func(text string) func(string) {
		return func(rec string) {
			if err := os.WriteFile(filepath.Join(rec, "errors"), []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	_, _, in, _, err := runLoad(t, PostgreSQL, []string{"pg_isready", "psql"}, errorsOf(`ERROR:  role "postgres" already exists`+"\n"))
	if err != nil {
		t.Fatalf("an existing role failed the load: %v", err)
	}
	want := "== psql\nDROP DATABASE \"demo\";\n== psql\nDROP SCHEMA \"public\" CASCADE;\n== psql\n-- the dump\n"
	if in != want {
		t.Errorf("psql read\n%s\nwant\n%s", in, want)
	}
	if _, _, _, _, err := runLoad(t, PostgreSQL, []string{"pg_isready", "psql"}, errorsOf("ERROR:  relation \"demo\" already exists\n")); err == nil {
		t.Error("an error of the dump did not fail the load")
	}
}

func TestMariaDBFlushesThePrivilegesAfterTheDump(t *testing.T) {
	argv, _, _, _, err := runLoad(t, MariaDB, []string{"mariadb"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	l := strings.Split(strings.TrimSuffix(argv, "\n"), "\n")
	if n := len(l); n < 6 || l[n-5] != "--user=root" || strings.Join(l[n-3:], " ") != "--user=root -e FLUSH PRIVILEGES" {
		t.Errorf("the dump was not loaded as root and then flushed:\n%s", argv)
	}
}

func TestMongoRestoreReplacesTheCollections(t *testing.T) {
	argv, _, _, _, _ := runLoad(t, MongoDB, []string{"mongosh", "mongorestore"}, nil)
	if !strings.HasSuffix(argv, "/mongorestore\n--archive\n--drop\n--quiet\n") {
		t.Errorf("a mongo without users is not restored plainly with --drop:\n%s", argv)
	}
}

func TestRedisPutsTheFileInPlaceAndEndsWithoutSaveUnlessItKeepsAnAppendOnlyFile(t *testing.T) {
	argv, _, _, rec, err := runLoad(t, Redis, []string{"redis-cli"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(rec, "dump.rdb")); string(b) != "-- the dump\n" {
		t.Errorf("the data file holds %q", b)
	}
	if !strings.Contains(argv, "\nSHUTDOWN\nNOSAVE\n") {
		t.Errorf("redis did not end without a save:\n%s", argv)
	}
	argv, _, _, rec, err = runLoad(t, Redis, []string{"redis-cli"}, func(rec string) {
		if err := os.WriteFile(filepath.Join(rec, "appendonly"), []byte("yes"), 0o600); err != nil {
			t.Fatal(err)
		}
	})
	if _, serr := os.Stat(filepath.Join(rec, "dump.rdb")); err != nil || serr == nil || strings.Contains(argv, "SHUTDOWN") {
		t.Errorf("a redis with an append-only file was touched: %v, %v\n%s", err, serr, argv)
	}
}

func TestLoadCommandIsAConstantScriptForEveryKind(t *testing.T) {
	for _, k := range []Kind{PostgreSQL, MariaDB, MySQL, MongoDB, Redis} {
		c := LoadCommand(k)
		if len(c) != 4 || c[0] != "sh" || c[1] != "-c" || c[3] != "qhost-load" || !Known(k) {
			t.Errorf("%s: command %q", k, c)
		}
	}
	if LoadCommand("unknown") != nil || Known("unknown") {
		t.Error("an unknown kind has a command")
	}
}
