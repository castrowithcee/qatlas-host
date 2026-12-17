package stacks

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func scanOf(t *testing.T, compose string, extra map[string]string) (MoveScan, Stack) {
	t.Helper()
	files := map[string]string{"compose.yaml": compose}
	for k, v := range extra {
		files[k] = v
	}
	s := one(t, files)
	return ScanMove(s), s
}

func TestScanMoveOutsideBinds(t *testing.T) {
	compose := "services:\n  app:\n    image: demo/app:1\n    volumes:\n" +
		"      - ./data:/data\n      - /etc/localtime.d:/a\n      - /devices:/b\n      - /proc/../srv:/c\n      - /dev/../etc/localtime:/d\n" +
		"      - ../shared:/shared\n      - ~/notes:/notes\n      - ./sub/../kept:/kept\n" +
		"      - type: bind\n        source: /srv/other\n        target: /other\n" +
		"      - ${DATA_ROOT}/db:/db\n"
	got, s := scanOf(t, compose, map[string]string{".env": "DATA_ROOT=/mnt/hidden-value\n"})
	want := []string{"app: ${DATA_ROOT}/db", "app: /devices", "app: /etc/localtime.d", "app: /etc/localtime", "app: /srv", "app: /srv/other", "app: ~/notes",
		"app: " + filepath.Join(filepath.Dir(s.Dir), "shared")}
	slices.Sort(want)
	if !slices.Equal(got.OutsideBinds, want) {
		t.Fatalf("outside = %v, want %v", got.OutsideBinds, want)
	}
	if strings.Contains(strings.Join(got.OutsideBinds, " "), "hidden-value") {
		t.Fatalf("a value of .env is listed: %v", got.OutsideBinds)
	}
}

func TestScanMoveAbsolutePathInsideTheFolderStays(t *testing.T) {
	s := one(t, map[string]string{"compose.yaml": "services:\n  app:\n    image: demo/app:1\n"})
	s.Env = map[string]string{}
	inside := "services:\n  app:\n    volumes:\n      - " + s.Dir + "/data:/data\n"
	if err := os.WriteFile(filepath.Join(s.Dir, "compose.yaml"), []byte(inside), 0o644); err != nil {
		t.Fatal(err)
	}
	got := ScanMove(s)
	if len(got.OutsideBinds) != 0 || !slices.Equal(got.InsideAbsBinds, []string{"app: " + s.Dir + "/data"}) {
		t.Fatalf("scan = %+v", got)
	}
}

func TestScanMoveSymlinkLeadingOut(t *testing.T) {
	s := one(t, map[string]string{"compose.yaml": "services:\n  app:\n    image: demo/app:1\n    volumes:\n      - ./link:/x\n"})
	if err := os.Symlink(t.TempDir(), filepath.Join(s.Dir, "link")); err != nil {
		t.Fatal(err)
	}
	if got := ScanMove(s); !slices.Equal(got.OutsideBinds, []string{"app: " + filepath.Join(s.Dir, "link")}) {
		t.Fatalf("outside = %v", got.OutsideBinds)
	}
}

func TestScanMoveVolumes(t *testing.T) {
	compose := "services:\n  app:\n    image: demo/app:1\n    volumes:\n      - shared:/shared\n      - /cache\n" +
		"      - type: volume\n        target: /tmp2\n      - ${MISSING_DIR}/x:/x\n      - ${MISSING_VOL}:/y\n" +
		"volumes:\n  shared:\n    external: true\n    name: demo-shared\n  own: {}\n"
	got, _ := scanOf(t, compose, nil)
	if !slices.Equal(got.ExternalVolumes, []string{"demo-shared"}) || !slices.Equal(got.AnonymousVolumes, []string{"app"}) {
		t.Fatalf("scan = %+v", got)
	}
	if !slices.Equal(got.Unresolved, []string{"app: $MISSING_DIR", "app: $MISSING_VOL"}) {
		t.Fatalf("unresolved = %v", got.Unresolved)
	}
}

func TestScanMoveNamesAFileItCannotParse(t *testing.T) {
	s := one(t, map[string]string{"compose.yaml": "services:\n  app:\n    image: demo/app:1\n"})
	if err := os.WriteFile(filepath.Join(s.Dir, "compose.yaml"), []byte("services: [unclosed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := ScanMove(s); !slices.Equal(got.Unreadable, []string{"compose.yaml"}) {
		t.Fatalf("unreadable = %v", got.Unreadable)
	}
}

func TestScanMoveNamedVolumeWithDataElsewhere(t *testing.T) {
	compose := "services:\n  app:\n    image: demo/app:1\nvolumes:\n" +
		"  nas:\n    driver_opts:\n      type: nfs\n      o: addr=198.51.100.7,user=demo,password=hunter2-secret\n      device: \":/export/demo\"\n" +
		"  share:\n    driver_opts:\n      type: cifs\n      o: password=hunter2-secret\n" +
		"  disk:\n    driver_opts:\n      type: none\n      o: bind\n      device: /mnt/disk1/demo\n" +
		"  moved:\n    driver_opts:\n      device: ${VOL_DIR}/x\n" +
		"  kept:\n    driver_opts:\n      type: none\n      o: bind\n      device: ./data\n"
	got, _ := scanOf(t, compose, nil)
	want := []string{"volume disk: /mnt/disk1/demo", "volume nas: :/export/demo", "volume share: type cifs"}
	if !slices.Equal(got.OutsideBinds, want) || !slices.Equal(got.Unresolved, []string{"volume moved: $VOL_DIR"}) {
		t.Fatalf("scan = %+v", got)
	}
	if strings.Contains(strings.Join(got.OutsideBinds, " "), "hunter2") {
		t.Fatalf("an option is listed: %v", got.OutsideBinds)
	}
}

func TestScanMoveFilesOutsideTheFolder(t *testing.T) {
	compose := "services:\n  app:\n    image: demo/app:1\n    env_file:\n      - ./app.env\n      - ../shared.env\n      - path: /etc/demo/opt.env\n        required: false\n      - /etc/demo/must.env\n" +
		"    label_file: ../labels\n    build:\n      context: ../ctx\n      dockerfile: Dockerfile\n" +
		"  inner:\n    build:\n      context: .\n      dockerfile: /srv/Dockerfile\n  remote:\n    build: https://example.test/repo.git\n" +
		"  vars:\n    env_file: ${CONF_DIR}/x.env\n" +
		"configs:\n  c:\n    file: /etc/demo/c.conf\nsecrets:\n  s:\n    file: ../s.txt\n"
	got, s := scanOf(t, compose, nil)
	parent := filepath.Dir(s.Dir)
	want := []string{
		"app build.context: " + filepath.Join(parent, "ctx"), "app build.dockerfile: " + filepath.Join(parent, "ctx", "Dockerfile"),
		"app: " + filepath.Join(parent, "labels"), "app: " + filepath.Join(parent, "shared.env"), "app: /etc/demo/must.env",
		"configs.c: /etc/demo/c.conf", "inner build.dockerfile: /srv/Dockerfile", "secrets.s: " + filepath.Join(parent, "s.txt"),
	}
	slices.Sort(want)
	if !slices.Equal(got.OutsideFiles, want) || !slices.Equal(got.Unresolved, []string{"vars: $CONF_DIR"}) {
		t.Fatalf("scan = %+v\nwant %v", got, want)
	}
}

func TestScanMoveDoesNotFollowIncludeAndExtends(t *testing.T) {
	compose := "include:\n  - other.yaml\n  - path: [a.yaml, b.yaml]\nservices:\n  app:\n    image: demo/app:1\n    extends:\n      file: base.yaml\n      service: base\n"
	got, _ := scanOf(t, compose, nil)
	want := []string{"app: extends base.yaml", "include a.yaml", "include b.yaml", "include other.yaml"}
	if !slices.Equal(got.Skipped, want) {
		t.Fatalf("skipped = %v", got.Skipped)
	}
}

func TestScanMoveMergesExternalVolumesByKey(t *testing.T) {
	base := "services:\n  app:\n    image: demo/app:1\nvolumes:\n  shared:\n    external: true\n  plain: {}\n"
	override := "volumes:\n  shared:\n    name: demo-shared\n  plain:\n    external: true\n"
	got, _ := scanOf(t, base, map[string]string{"compose.override.yaml": override})
	if !slices.Equal(got.ExternalVolumes, []string{"demo-shared", "plain"}) {
		t.Fatalf("external = %v", got.ExternalVolumes)
	}
}

func TestScanMoveSystemPathsOnlyWarn(t *testing.T) {
	compose := "services:\n  app:\n    image: demo/app:1\n    volumes:\n" +
		"      - /var/run/docker.sock:/a\n      - /run/docker.sock:/b\n      - /etc/localtime:/c:ro\n      - /etc/timezone:/d\n" +
		"      - /proc:/e\n      - /sys/fs/cgroup:/f\n      - /dev/dri//:/g\n      - type: bind\n        source: /etc//localtime\n        target: /h\n"
	got, _ := scanOf(t, compose, nil)
	want := []string{"app: /dev/dri", "app: /etc/localtime", "app: /etc/timezone", "app: /proc", "app: /run/docker.sock", "app: /sys/fs/cgroup", "app: /var/run/docker.sock"}
	if !slices.Equal(got.SystemBinds, want) || len(got.OutsideBinds) != 0 {
		t.Fatalf("system = %v, outside = %v", got.SystemBinds, got.OutsideBinds)
	}
}

func TestScanMoveALinkLeadingToASystemPathBlocks(t *testing.T) {
	s := one(t, map[string]string{"compose.yaml": "services:\n  app:\n    image: demo/app:1\n    volumes:\n      - ./link:/x\n"})
	if err := os.Symlink("/etc/localtime", filepath.Join(s.Dir, "link")); err != nil {
		t.Fatal(err)
	}
	if got := ScanMove(s); len(got.SystemBinds) != 0 || !slices.Equal(got.OutsideBinds, []string{"app: " + filepath.Join(s.Dir, "link")}) {
		t.Fatalf("scan = %+v", got)
	}
}
