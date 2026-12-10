// Package dbdump dumps the databases of running containers before the regular backup, without stopping them. It
// knows a database by the image of its container, runs the dump tool of that image inside the container with the
// environment of the container and keeps the last dump of each container in a folder only its owner reads.
//
// Image names, labels and the environment of a container are foreign content: no value of them reaches a shell
// script or a command line. The scripts are constants and read the credentials from the environment of the
// container themselves, so no secret is an argument of any process.
package dbdump

import "strings"

// Kind is a database qhost knows how to dump.
type Kind string

// The databases qhost dumps.
const (
	PostgreSQL Kind = "postgresql"
	MariaDB    Kind = "mariadb"
	MySQL      Kind = "mysql"
	MongoDB    Kind = "mongodb"
	Redis      Kind = "redis"
)

// images maps the last part of an image name to the database it runs: the official images, the images of Bitnami
// and the common images built on top of them. Only the whole name counts, so postgres-exporter is no database.
var images = map[string]Kind{
	"postgres": PostgreSQL, "postgresql": PostgreSQL, "postgis": PostgreSQL, "pgvector": PostgreSQL,
	"pgvecto-rs": PostgreSQL, "timescaledb": PostgreSQL, "timescaledb-ha": PostgreSQL,
	"mariadb": MariaDB,
	"mysql":   MySQL, "mysql-server": MySQL, "percona": MySQL, "percona-server": MySQL,
	"mongo": MongoDB, "mongodb": MongoDB, "mongodb-community-server": MongoDB,
	"redis": Redis, "redis-stack-server": Redis, "valkey": Redis,
}

// Detect names the database the image runs, or "" for an image qhost does not know. image is a reference as the
// engine reports it, such as docker.io/bitnami/postgresql:16 or postgres@sha256:...
func Detect(image string) Kind {
	name, _, _ := strings.Cut(image, "@")
	if i := strings.LastIndex(name, ":"); i > strings.LastIndex(name, "/") {
		name = name[:i]
	}
	name = name[strings.LastIndex(name, "/")+1:]
	return images[strings.ToLower(name)]
}
