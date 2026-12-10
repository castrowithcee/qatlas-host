package dbdump

import "strings"

// The scripts run with sh inside the container and write the dump to their standard output. They are constants:
// whatever they need, the credentials above all, they read from the environment of the container, the variables of
// the official images and of Bitnami, or from the file a *_FILE variable names. A secret only ever sits in a
// variable of the script or in a file of the container, never in the arguments of a process.
var scripts = map[Kind]string{
	PostgreSQL: lines(pgAuth, `exec pg_dumpall`),
	MariaDB:    mysqlScript,
	MySQL:      mysqlScript,
	MongoDB: lines(mongoAuth,
		`if [ -z "$u" ]; then exec mongodump --archive --quiet; fi`,
		mongoConfig,
		`mongodump --archive --quiet --authenticationDatabase admin --username "$u" --config "$c"`),
	Redis: lines(redisAuth,
		`before="$("$r" LASTSAVE)" || exit 1`,
		`case "$before" in ''|*[!0-9]*) echo "LASTSAVE did not answer a time: $before" >&2; exit 1;; esac`,
		`"$r" BGSAVE >/dev/null`,
		// The save runs in the background: wait until its time is newer, at most an hour, or it failed.
		`i=0`,
		`while [ "$("$r" LASTSAVE)" = "$before" ]; do`,
		`  i=$((i+1)); if [ "$i" -gt 3600 ]; then echo "the background save did not end within an hour" >&2; exit 1; fi`,
		`  case "$("$r" INFO persistence)" in *rdb_bgsave_in_progress:0*rdb_last_bgsave_status:err*) `+
			`echo "the background save failed; the log of the container tells why" >&2; exit 1;; esac`,
		`  sleep 1`,
		`done`,
		redisFile,
		`exec cat "$dir/$file"`),
}

// The parts of the scripts that find the credentials in the environment of the container; the dump and the load
// of a kind share them.
var (
	pgAuth = lines(
		`export PGUSER="${POSTGRES_USER:-postgres}"`,
		`if [ -z "${PGPASSWORD:-}" ]; then`,
		`  if [ -z "${POSTGRES_PASSWORD:-}" ] && [ -n "${POSTGRES_PASSWORD_FILE:-}" ]; then POSTGRES_PASSWORD="$(cat "$POSTGRES_PASSWORD_FILE")" || exit 1; fi`,
		`  p="${POSTGRES_PASSWORD:-${POSTGRESQL_POSTGRES_PASSWORD:-}}"`,
		`  if [ -z "$p" ] && [ "${POSTGRESQL_USERNAME:-postgres}" = postgres ]; then p="${POSTGRESQL_PASSWORD:-}"; fi`,
		`  if [ -n "$p" ]; then export PGPASSWORD="$p"; fi`,
		`fi`)
	mysqlAuth = lines(
		`p="${MARIADB_ROOT_PASSWORD:-${MYSQL_ROOT_PASSWORD:-}}"`,
		`f="${MARIADB_ROOT_PASSWORD_FILE:-${MYSQL_ROOT_PASSWORD_FILE:-}}"`,
		`if [ -z "$p" ] && [ -n "$f" ]; then p="$(cat "$f")" || exit 1; fi`,
		`if [ -n "$p" ]; then export MYSQL_PWD="$p"; fi`)
	mongoAuth = lines(
		`u="${MONGO_INITDB_ROOT_USERNAME:-}"; p="${MONGO_INITDB_ROOT_PASSWORD:-}"`,
		`if [ -z "$u" ] && [ -n "${MONGO_INITDB_ROOT_USERNAME_FILE:-}" ]; then u="$(cat "$MONGO_INITDB_ROOT_USERNAME_FILE")" || exit 1; fi`,
		`if [ -z "$p" ] && [ -n "${MONGO_INITDB_ROOT_PASSWORD_FILE:-}" ]; then p="$(cat "$MONGO_INITDB_ROOT_PASSWORD_FILE")" || exit 1; fi`,
		`if [ -z "$u" ] && [ -n "${MONGODB_ROOT_PASSWORD:-}" ]; then u="${MONGODB_ROOT_USER:-root}"; p="$MONGODB_ROOT_PASSWORD"; fi`)
	// mongoConfig writes the password into a file of options for the tools, so it never is an argument.
	mongoConfig = lines(
		`c="$(mktemp)" || exit 1`,
		`trap 'rm -f "$c"' EXIT`,
		`printf '%s' "$p" | sed 's/[\\"]/\\&/g; s/^/password: "/; s/$/"/' > "$c" || exit 1`)
	redisAuth = lines(
		`if command -v redis-cli >/dev/null 2>&1; then r=redis-cli; elif command -v valkey-cli >/dev/null 2>&1; then r=valkey-cli; `+
			`else echo "the container has neither redis-cli nor valkey-cli" >&2; exit 1; fi`,
		`p="${REDIS_PASSWORD:-${VALKEY_PASSWORD:-}}"`,
		`if [ -z "$p" ] && [ -n "${REDIS_PASSWORD_FILE:-}" ]; then p="$(cat "$REDIS_PASSWORD_FILE")" || exit 1; fi`,
		`if [ -n "$p" ]; then export REDISCLI_AUTH="$p" VALKEYCLI_AUTH="$p"; fi`)
	// redisFile names the folder and the file Redis keeps its data in.
	redisFile = lines(`dir="$("$r" CONFIG GET dir | sed -n 2p)"; file="$("$r" CONFIG GET dbfilename | sed -n 2p)"`,
		`dir="${dir:-/data}"; file="${file:-dump.rdb}"`)
)

// mysqlScript dumps every database of MariaDB or MySQL as root in one transaction each, with mariadb-dump where the
// image has it and mysqldump otherwise. The password reaches the tool through MYSQL_PWD.
var mysqlScript = lines(mysqlAuth,
	`if command -v mariadb-dump >/dev/null 2>&1; then d=mariadb-dump; else d=mysqldump; fi`,
	`exec "$d" --user=root --all-databases --single-transaction --routines --events`)

// lines joins the lines of a script; a part that ends in a newline already is taken as it is.
func lines(l ...string) string {
	var b strings.Builder
	for _, s := range l {
		b.WriteString(s)
		if !strings.HasSuffix(s, "\n") {
			b.WriteString("\n")
		}
	}
	return b.String()
}

// extensions name the file of a dump by what it holds.
var extensions = map[Kind]string{PostgreSQL: ".sql", MariaDB: ".sql", MySQL: ".sql", MongoDB: ".archive", Redis: ".rdb"}

// Command is what runs in the container to dump a database of kind k: sh with a constant script, nil for a kind
// qhost does not know.
func Command(k Kind) []string {
	s, ok := scripts[k]
	if !ok {
		return nil
	}
	return []string{"sh", "-c", s, "qhost-dump"}
}

// FileName is the name of the dump of the Compose service service, a database of kind k.
func FileName(service string, k Kind) string { return service + extensions[k] }
