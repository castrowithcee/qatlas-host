package service

import (
	"slices"
	"testing"
)

func TestTraefikArgsKeepValuesThatMayHoldASecret(t *testing.T) {
	got := traefikArgs([]string{"traefik", "--entryPoints.web.address=:80", "--providers.docker", "--providers.docker.exposedByDefault", "false",
		"-providers.file.directory=/routes", "--certificatesresolvers.le.acme.email=me", "--providers.redis.password", "example", "--api.dashboard=true",
		"--providers.docker.endpoint=tcp://user:example@proxy:2375"})
	want := []string{"entryPoints.web.address=:80", "providers.docker=true", "providers.docker.exposedByDefault=false", "providers.file.directory=/routes",
		"certificatesresolvers.le.acme.email", "providers.redis.password", "api.dashboard", "providers.docker.endpoint"}
	if got.Other || !slices.Equal(got.Args, want) {
		t.Errorf("%+v", got)
	}
	if got := traefikArgs([]string{"sh", "-c", "traefik --providers.docker"}); !got.Other || len(got.Args) != 0 {
		t.Errorf("%+v", got)
	}
}
