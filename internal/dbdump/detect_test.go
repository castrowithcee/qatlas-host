package dbdump

import "testing"

func TestDetectKnowsTheOfficialImagesAndCommonVariants(t *testing.T) {
	for image, want := range map[string]Kind{
		"postgres":           PostgreSQL,
		"postgres:16-alpine": PostgreSQL,
		"docker.io/library/postgres:17@sha256:0123abcd": PostgreSQL,
		"bitnami/postgresql:16":                         PostgreSQL,
		"postgis/postgis:16-3.4":                        PostgreSQL,
		"pgvector/pgvector:pg16":                        PostgreSQL,
		"ghcr.io/example/postgres:14-vectors":           PostgreSQL,
		"registry.example.test:5000/postgres":           PostgreSQL,
		"timescale/timescaledb:latest-pg16":             PostgreSQL,
		"mariadb:11":                                    MariaDB,
		"lscr.io/linuxserver/mariadb":                   MariaDB,
		"mysql:8.4":                                     MySQL,
		"mysql/mysql-server:8.0":                        MySQL,
		"mongo:7":                                       MongoDB,
		"bitnami/mongodb:7.0":                           MongoDB,
		"redis:7-alpine":                                Redis,
		"valkey/valkey:8":                               Redis,
		"Redis:7":                                       Redis,
	} {
		if got := Detect(image); got != want {
			t.Errorf("Detect(%q) = %q, want %q", image, got, want)
		}
	}
}

func TestDetectTakesNoNameThatOnlyContainsADatabase(t *testing.T) {
	for _, image := range []string{
		"prometheuscommunity/postgres-exporter", "oliver006/redis_exporter:v1", "dpage/pgadmin4", "adminer",
		"redis-commander", "example/app-with-mysql-client", "postgres-backup", "registry.example.test:5000/app",
		"sha256:0123456789abcdef", "",
	} {
		if got := Detect(image); got != "" {
			t.Errorf("Detect(%q) = %q, want none", image, got)
		}
	}
}
