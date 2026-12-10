package dbdump

// The load scripts run with sh inside the running container and read a dump of their kind from their standard
// input. Like the dump scripts they are constants and take the credentials from the environment of the container,
// never from an argument. Each first waits until the database answers, since the restore starts its container just
// before.
var loadScripts = map[Kind]string{
	// pg_dumpall without --clean creates every database but postgres and the templates and fills postgres: those
	// databases and the schemas of postgres are dropped first, so the dump does not meet its own tables. It also
	// creates the roles that exist already, which psql reports and passes over; any other error fails the load.
	PostgreSQL: lines(pgAuth, waitUp,
		`up pg_isready -q`,
		`q() { psql -X -q -v ON_ERROR_STOP=1 -d postgres "$@"; }`,
		`l="$(q -At -c "SELECT format('DROP DATABASE %I;', datname) FROM pg_database WHERE datname NOT IN ('postgres', 'template0', 'template1')")" || exit 1`,
		`printf '%s\n' "$l" | q >/dev/null || exit 1`,
		`l="$(q -At -c "SELECT format('DROP SCHEMA %I CASCADE;', nspname) FROM pg_namespace WHERE nspname NOT LIKE 'pg\_%' AND nspname <> 'information_schema'")" || exit 1`,
		`printf '%s\n' "$l" | q >/dev/null || exit 1`,
		`q -c 'CREATE SCHEMA IF NOT EXISTS public' >/dev/null || exit 1`,
		`e="$(psql -X -q -d postgres 2>&1 >/dev/null)"; rc=$?`,
		`bad="$(printf '%s\n' "$e" | grep 'ERROR:' | grep -v 'role ".*" already exists')"`,
		`if [ "$rc" -ne 0 ] || [ -n "$bad" ]; then printf '%s\n' "${bad:-$e}" | head -n 20 >&2; exit 1; fi`),
	// The dump of all databases drops each table before it creates it again; the privileges it brings take effect
	// with the flush.
	MariaDB: mysqlLoad,
	MySQL:   mysqlLoad,
	// --drop replaces each collection of the archive instead of adding to it.
	MongoDB: lines(mongoAuth, waitUp,
		`up sh -c 'mongosh --quiet --eval 1 || mongo --quiet --eval 1'`,
		`if [ -z "$u" ]; then exec mongorestore --archive --drop --quiet; fi`,
		mongoConfig,
		`mongorestore --archive --drop --quiet --authenticationDatabase admin --username "$u" --config "$c"`),
	// A running Redis cannot read a data file, so the script puts the file in its place and ends the server without
	// a save; the start of the stack then loads it. A Redis that keeps an append-only file loads that file instead,
	// which comes back with its folder, so the dump stays aside.
	Redis: lines(redisAuth, waitUp,
		`up "$r" PING`,
		`if [ "$("$r" CONFIG GET appendonly | sed -n 2p)" = yes ]; then cat >/dev/null; exit 0; fi`,
		redisFile,
		`cat > "$dir/.qhost-restore.rdb" && mv -f "$dir/.qhost-restore.rdb" "$dir/$file" || exit 1`,
		`"$r" SHUTDOWN NOSAVE >/dev/null 2>&1`,
		`exit 0`),
}

// waitUp defines up, which repeats its command until it succeeds, at most two minutes.
const waitUp = `up() { i=0; until "$@" >/dev/null 2>&1; do i=$((i+1)); ` +
	`if [ "$i" -gt 120 ]; then echo "the database did not answer within two minutes" >&2; exit 1; fi; sleep 1; done; }`

var mysqlLoad = lines(mysqlAuth, waitUp,
	`if command -v mariadb >/dev/null 2>&1; then c=mariadb; else c=mysql; fi`,
	`up "$c" --user=root -e 'SELECT 1'`,
	`"$c" --user=root || exit 1`,
	`exec "$c" --user=root -e 'FLUSH PRIVILEGES'`)

// LoadCommand is what runs in the container to load a dump of kind k from its standard input: sh with a constant
// script, nil for a kind qhost does not know.
func LoadCommand(k Kind) []string {
	s, ok := loadScripts[k]
	if !ok {
		return nil
	}
	return []string{"sh", "-c", s, "qhost-load"}
}

// Known reports whether k is a kind qhost dumps and loads.
func Known(k Kind) bool { _, ok := scripts[k]; return ok }
