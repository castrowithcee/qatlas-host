package stacks

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

const importFolder = "/srv/demo"

func importScanOf(t *testing.T, compose string, files map[string]string, src ImportSource) ImportScan {
	t.Helper()
	all := map[string]string{"compose.yaml": compose}
	for k, v := range files {
		all[k] = v
	}
	src.Folder = importFolder
	return ScanImport(one(t, all), src)
}

func TestScanImportNamesWhatAServiceMayDoOnTheHost(t *testing.T) {
	got := importScanOf(t, `services:
  app:
    image: demo/app:${TAG}
    privileged: ${PRIV:-true}
    cap_add: [NET_ADMIN]
    devices: ["/dev/kvm:/dev/kvm"]
    network_mode: host
    pid: ${MODE}
    ipc: private
    userns_mode: host
    security_opt: ["seccomp=unconfined"]
  quiet:
    build: .
    image: demo/quiet:1
    privileged: false
    networks: [proxy]
networks:
  proxy:
    external: true
    name: shared-proxy
volumes:
  own:
  named:
    name: demo-named
  other:
    external: true
  disk:
    driver_opts: {type: none, o: "bind,password=invented-value", device: /mnt/disk}
`, map[string]string{".env": "TAG=1.2\nMODE=host\n"}, ImportSource{})
	want := []HostRight{{"app", "cap_add", "NET_ADMIN"}, {"app", "devices", "/dev/kvm:/dev/kvm"}, {"app", "network_mode", "host"}, {"app", "pid", "host"},
		{"app", "privileged", "true"}, {"app", "security_opt", "seccomp=unconfined"}, {"app", "userns_mode", "host"}, {"network proxy", "external", "shared-proxy"},
		{"volume disk", "driver_opts.device", "/mnt/disk"}, {"volume disk", "driver_opts.type", "none"}, {"volume other", "external", "other"}}
	if !reflect.DeepEqual(got.Rights, want) {
		t.Errorf("rights = %+v", got.Rights)
	}
	if !slices.Equal(got.Images, []string{"demo/app:1.2"}) || !slices.Equal(got.Builds, []string{"quiet"}) {
		t.Errorf("images %q, builds %q", got.Images, got.Builds)
	}
	if want := map[string]string{"own": "demo-stack_own", "named": "demo-named", "disk": "demo-stack_disk"}; !reflect.DeepEqual(got.Volumes, want) {
		t.Errorf("volumes = %v", got.Volumes)
	}
}

func TestScanImportFollowsEveryPathThroughTheLinksOfTheArchive(t *testing.T) {
	src := ImportSource{Links: map[string]string{"data/etc": "/etc", "up": "..", "hop": "data/etc/../..", "in": "/srv/demo/data", "loop": "loop", "sock": "/run"}}
	got := importScanOf(t, `services:
  app:
    image: demo/app:1
    volumes:
      - ./data:/data
      - ./data/etc/shadow-that-is-not-there:/a:ro
      - ./up/x:/b
      - ./hop:/c
      - ./in/kept:/d
      - /srv/demo/data/kept:/e
      - ./loop:/f
      - ./sock:/g
      - /var/run/docker.sock:/var/run/docker.sock
      - ~/notes:/h
      - ${WHERE:-./data}:/i
      - {type: bind, source: ../next, target: /j}
      - cache:/k
volumes: {cache: {}}
`, map[string]string{".env": "WHERE=/etc/demo\n"}, src)
	want := []HostMount{{Service: "app", Path: "../next", Target: "/srv/next"}, {Service: "app", Path: "./data/etc/shadow-that-is-not-there", Target: "/etc/shadow-that-is-not-there", ReadOnly: true},
		{Service: "app", Path: "./hop", Target: "/", Socket: true}, {Service: "app", Path: "./loop"}, {Service: "app", Path: "./sock", Target: "/run", Socket: true},
		{Service: "app", Path: "./up/x", Target: "/srv/x"}, {Service: "app", Path: "/etc/demo"}, {Service: "app", Path: "/var/run/docker.sock", Socket: true}, {Service: "app", Path: "~/notes"}}
	if !reflect.DeepEqual(got.Mounts, want) {
		t.Errorf("mounts = %+v", got.Mounts)
	}
	if len(got.Unresolved) != 0 {
		t.Errorf("unresolved = %q", got.Unresolved)
	}
}

// Every way to hide a value from the reader ends as unclear, never as harmless.
func TestScanImportNamesWhatItCannotResolve(t *testing.T) {
	compose := "services:\n  app:\n    image: demo/app:1\n    pid: ${V:-private}\n    volumes:\n      - ${V:-./data}:/a\n      - ${V:-cache}\n      - {type: \"${V:-volume}\", source: /etc, target: /b}\n"
	for name, c := range map[string]struct {
		env string
		src ImportSource
	}{
		"secrets.env":       {"V=./data\n", ImportSource{SecretNames: []string{"V"}}},
		"a variable in it":  {"R=/\nV=${R}\n", ImportSource{}},
		"a line of .env":    {"V=./data\nno value\n", ImportSource{}},
		"a line of secrets": {"V=./data\n", ImportSource{SecretsUnclear: true}},
	} {
		got := importScanOf(t, compose, map[string]string{".env": c.env}, c.src)
		if len(got.Rights) != 1 || got.Rights[0].Value != "$V" || len(got.Unresolved) == 0 || !strings.Contains(strings.Join(got.Unresolved, "|"), "$V") {
			t.Errorf("%s: rights %+v, unresolved %q", name, got.Rights, got.Unresolved)
		}
	}
	got := importScanOf(t, strings.ReplaceAll(compose, "${V:", "${HOME:"), map[string]string{".env": "HOME=./data\n"}, ImportSource{})
	if len(got.Rights) != 1 || len(got.Unresolved) == 0 {
		t.Errorf("a variable of the service: %+v", got)
	}
	got = importScanOf(t, "services:\n  app:\n    image: demo/app:1\n---\nservices:\n  app:\n    privileged: true\n", nil, ImportSource{})
	if !slices.Equal(got.Unreadable, []string{"compose.yaml"}) {
		t.Errorf("a second document: %+v", got)
	}
	got = importScanOf(t, "include: [other.yaml]\nservices:\n  app:\n    extends: {file: base.yaml, service: x}\n    env_file: [{path: /etc/demo.env, required: false}]\n", nil, ImportSource{})
	if len(got.Skipped) != 2 || !slices.Equal(got.OutsideFiles, []string{"app: /etc/demo.env"}) {
		t.Errorf("references: %+v", got)
	}
}
