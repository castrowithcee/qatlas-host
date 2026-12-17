package appnet

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
	"github.com/castrowithcee/qatlas-host/internal/formatnum/formatnumtest"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

const plain = "services:\n  web:\n    image: nginx\n  db:\n    image: postgres\n"

// newStack writes a stack folder called demo below a fresh source folder and returns the stack and a store
// in a fresh state directory.
func newStack(t *testing.T, compose string) (stacks.Stack, *Store, string) {
	t.Helper()
	root, state := t.TempDir(), t.TempDir()
	dir := filepath.Join(root, "demo")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "compose.yaml"), []byte(compose), 0o600); err != nil {
		t.Fatal(err)
	}
	return stacks.Stack{Name: "demo", Folder: "demo", Dir: dir, ComposeFiles: []string{"compose.yaml"}}, Open(state), state
}

func TestNoJoinCreatesNothingAndChangesNothing(t *testing.T) {
	st, s, state := newStack(t, plain)
	got, err := s.With(st)
	if err != nil || len(got.ExtraComposeFiles) != 0 {
		t.Fatalf("With = %v, %v", got.ExtraComposeFiles, err)
	}
	if status, err := s.Status(st); err != nil || status.State != StateNone || status.Network != "qhost-proxy-demo" {
		t.Fatalf("Status = %+v, %v", status, err)
	}
	if err := s.Remove(st); err != nil {
		t.Fatal(err)
	}
	if left, _ := os.ReadDir(state); len(left) != 0 {
		t.Fatalf("the state directory holds %v", left)
	}
	var none *Store
	if got, err := none.With(st); err != nil || len(got.ExtraComposeFiles) != 0 {
		t.Fatalf("nil store: %v, %v", got.ExtraComposeFiles, err)
	}
}

func TestSetWritesThePrivateFileAndWithPassesItLast(t *testing.T) {
	st, s, state := newStack(t, plain)
	st.ExtraComposeFiles = []string{"/other/first.yml"}
	if err := s.Set(st, "web"); err != nil {
		t.Fatal(err)
	}
	dirName := strings.ReplaceAll(strings.TrimPrefix(filepath.Dir(st.Dir), "/"), "/", "-")
	path := filepath.Join(state, "networks", dirName, "demo.yml")
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("file: %v, %v", info, err)
	}
	for _, d := range []string{filepath.Join(state, "networks"), filepath.Dir(path)} {
		if fi, err := os.Stat(d); err != nil || fi.Mode().Perm() != 0o700 {
			t.Fatalf("folder %s: %v, %v", d, fi, err)
		}
	}
	got, err := s.With(st)
	if err != nil || len(got.ExtraComposeFiles) != 2 || got.ExtraComposeFiles[0] != "/other/first.yml" || got.ExtraComposeFiles[1] != path {
		t.Fatalf("With = %v, %v", got.ExtraComposeFiles, err)
	}
	if len(st.ExtraComposeFiles) != 1 {
		t.Fatal("With changed the stack it was given")
	}
	checkStatus(t, s, st)
	data, _ := os.ReadFile(path)
	want := "x-qhost-format: 1\nservices:\n  web:\n    networks:\n      default: {}\n      qhost-proxy-demo:\n        aliases:\n          - web.demo.qhost\nnetworks:\n  qhost-proxy-demo:\n    external: true\n"
	if !strings.HasSuffix(string(data), want) {
		t.Fatalf("file:\n%s", data)
	}
}

func checkStatus(t *testing.T, s *Store, st stacks.Stack) {
	t.Helper()
	status, _ := s.Status(st)
	if status.State != StateFile || len(status.Services) != 1 || status.Services[0] != "web" || status.Problem != "" {
		t.Fatalf("Status = %+v", status)
	}
}

func TestDefaultIsNamedOnlyForAServiceWithoutNetworks(t *testing.T) {
	own := "services:\n  web:\n    image: nginx\n    networks: [back]\nnetworks:\n  back: {}\n"
	for name, c := range map[string]struct {
		compose string
		want    bool
	}{"none": {plain, true}, "own": {own, false}} {
		t.Run(name, func(t *testing.T) {
			st, _, _ := newStack(t, c.compose)
			lines, err := Lines(st, "web")
			if err != nil {
				t.Fatal(err)
			}
			if has := strings.Contains(lines, "default: {}"); has != c.want {
				t.Fatalf("default in the lines = %v:\n%s", has, lines)
			}
			if !strings.Contains(lines, "qhost-proxy-demo:\n        aliases:\n          - web.demo.qhost") || !strings.Contains(lines, "external: true") {
				t.Fatalf("lines:\n%s", lines)
			}
		})
	}
}

func TestFileFollowsTheComposeFilesWhenTheNetworksOfTheServiceChange(t *testing.T) {
	st, s, _ := newStack(t, plain)
	if err := s.Set(st, "web"); err != nil {
		t.Fatal(err)
	}
	own := "services:\n  web:\n    image: nginx\n    networks: [back]\nnetworks:\n  back: {}\n"
	if err := os.WriteFile(filepath.Join(st.Dir, "compose.yaml"), []byte(own), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := s.With(st)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(got.ExtraComposeFiles[0])
	if strings.Contains(string(data), "default: {}") {
		t.Fatalf("the file still names default:\n%s", data)
	}
}

func TestServiceThatCannotJoinIsRefused(t *testing.T) {
	compose := "services:\n  host:\n    image: a\n    network_mode: host\n  side:\n    image: a\n    network_mode: service:host\n" +
		"  box:\n    image: a\n    network_mode: container:other\n  none:\n    image: a\n    network_mode: none\n  ok:\n    image: a\n"
	st, s, state := newStack(t, compose)
	for service, want := range map[string]string{
		"host": "network_mode: host", "side": "network_mode: service:host", "box": "network_mode: container:other",
		"none": "network_mode: none", "missing": `no service "missing"`,
	} {
		err := s.Set(st, service)
		if !errors.Is(err, ErrNotJoinable) || !strings.Contains(err.Error(), want) {
			t.Errorf("Set(%s) = %v, want %q", service, err, want)
		}
	}
	if err := s.Set(st, "missing"); err == nil || !strings.Contains(err.Error(), "box, host, none, ok, side") {
		t.Errorf("the services are not named: %v", err)
	}
	if left, _ := os.ReadDir(state); len(left) != 0 {
		t.Fatalf("a refused join left %v", left)
	}
	if err := s.Set(st, "ok"); err != nil {
		t.Fatal(err)
	}
}

func TestJoinInTheComposeFilesIsRecognisedAndCanBeTakenOver(t *testing.T) {
	compose := "services:\n  web:\n    image: nginx\n    networks:\n      - default\n      - proxy\nnetworks:\n  proxy:\n    external: true\n    name: qhost-proxy-demo\n"
	st, s, _ := newStack(t, compose)
	status, err := s.Status(st)
	if err != nil || status.State != StateCompose || len(status.Services) != 1 || status.Services[0] != "web" {
		t.Fatalf("Status = %+v, %v", status, err)
	}
	if got, err := s.With(st); err != nil || len(got.ExtraComposeFiles) != 0 {
		t.Fatalf("With = %v, %v", got.ExtraComposeFiles, err)
	}
	if err := s.Adopt(st, "db"); err == nil {
		t.Fatal("adopted a service that does not join")
	}
	if err := s.Adopt(st, ""); err != nil {
		t.Fatal(err)
	}
	// While the compose file holds the join, the file is kept but not passed.
	if got, _ := s.With(st); len(got.ExtraComposeFiles) != 0 {
		t.Fatal("the file is passed although the compose file joins")
	}
	if err := os.WriteFile(filepath.Join(st.Dir, "compose.yaml"), []byte(plain), 0o600); err != nil {
		t.Fatal(err)
	}
	status, _ = s.Status(st)
	if status.State != StateFile || status.Services[0] != "web" {
		t.Fatalf("after the user removed the lines: %+v", status)
	}
	got, _ := s.With(st)
	data, _ := os.ReadFile(got.ExtraComposeFiles[0])
	if !strings.Contains(string(data), "default: {}") {
		t.Fatalf("the file lacks default for a service without networks:\n%s", data)
	}
}

func TestExternalNetworkOfAnotherNameIsNoJoin(t *testing.T) {
	compose := "services:\n  web:\n    image: nginx\n    networks: [proxy]\nnetworks:\n  proxy:\n    external: true\n"
	st, s, _ := newStack(t, compose)
	if status, _ := s.Status(st); status.State != StateNone {
		t.Fatalf("Status = %+v", status)
	}
	if err := s.Adopt(st, ""); err == nil {
		t.Fatal("adopted nothing")
	}
}

func TestFileOfAnotherServiceOrGoneServiceIsNotPassed(t *testing.T) {
	st, s, _ := newStack(t, plain)
	if err := s.Set(st, "web"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(st.Dir, "compose.yaml"), []byte("services:\n  db:\n    image: a\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := s.With(st)
	if err != nil || len(got.ExtraComposeFiles) != 0 {
		t.Fatalf("With = %v, %v", got.ExtraComposeFiles, err)
	}
	if status, _ := s.Status(st); status.State != StateFile || !strings.Contains(status.Problem, `no service "web"`) {
		t.Fatalf("Status = %+v", status)
	}
	if err := s.Set(st, "db"); err != nil {
		t.Fatal(err)
	}
}

func TestRemoveDeletesTheFile(t *testing.T) {
	st, s, _ := newStack(t, plain)
	if err := s.Set(st, "web"); err != nil {
		t.Fatal(err)
	}
	if err := s.Remove(st); err != nil {
		t.Fatal(err)
	}
	if status, _ := s.Status(st); status.State != StateNone {
		t.Fatalf("Status = %+v", status)
	}
}

func TestFileWithAnUnknownFormatNumberIsRefusedAndKept(t *testing.T) {
	for name, doc := range formatnumtest.Cases(formatField, fileFormat, `"services":{"web":{}}`) {
		t.Run(name, func(t *testing.T) {
			st, s, _ := newStack(t, plain)
			path := s.path(st)
			// The same documents as YAML: JSON is YAML.
			formatnumtest.Seed(t, path, doc)
			for op, run := range map[string]func() error{
				"with":   func() error { _, err := s.With(st); return err },
				"status": func() error { _, err := s.Status(st); return err },
				"set":    func() error { return s.Set(st, "web") },
				"remove": func() error { return s.Remove(st) },
			} {
				err := run()
				formatnumtest.Refused(t, err, path)
				if !formatnum.Is(err) {
					t.Errorf("%s: %v", op, err)
				}
				formatnumtest.Unchanged(t, path, doc)
			}
		})
	}
}

func TestLinkInTheStateIsNeverFollowed(t *testing.T) {
	st, s, state := newStack(t, plain)
	elsewhere := t.TempDir()
	if err := os.Symlink(elsewhere, filepath.Join(state, "networks")); err != nil {
		t.Fatal(err)
	}
	if err := s.Set(st, "web"); err == nil {
		t.Fatal("wrote through a link")
	}
	if left, _ := os.ReadDir(elsewhere); len(left) != 0 {
		t.Fatalf("the link target holds %v", left)
	}
}

func TestMergeWithDockerComposeKeepsTheNetworksOfTheService(t *testing.T) {
	if err := exec.Command("docker", "compose", "version").Run(); err != nil {
		t.Skip("docker compose is not available")
	}
	own := "services:\n  web:\n    image: nginx\n    networks: [back]\nnetworks:\n  back: {}\n"
	for name, c := range map[string]struct {
		compose string
		want    []string
		not     string
	}{
		"none": {plain, []string{"default:", "qhost-proxy-demo:"}, ""},
		"own":  {own, []string{"back:", "qhost-proxy-demo:"}, "default:"},
	} {
		t.Run(name, func(t *testing.T) {
			st, s, _ := newStack(t, c.compose)
			if err := s.Set(st, "web"); err != nil {
				t.Fatal(err)
			}
			got, err := s.With(st)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			out, err := exec.CommandContext(ctx, "docker", "compose", "--project-directory", st.Dir, "-f", filepath.Join(st.Dir, "compose.yaml"),
				"-f", got.ExtraComposeFiles[0], "config", "--format", "json").CombinedOutput()
			if err != nil {
				t.Fatalf("docker compose config: %v\n%s", err, out)
			}
			var nets struct {
				Services map[string]struct {
					Networks map[string]any `json:"networks"`
				} `json:"services"`
			}
			if err := json.Unmarshal(out, &nets); err != nil {
				t.Fatal(err)
			}
			have := nets.Services["web"].Networks
			for _, w := range c.want {
				if _, ok := have[strings.TrimSuffix(w, ":")]; !ok {
					t.Errorf("web lacks the network %s: %v", w, have)
				}
			}
			if a, _ := json.Marshal(have["qhost-proxy-demo"]); !strings.Contains(string(a), Alias("demo", "web")) {
				t.Errorf("the proxy network gives web no alias: %s", a)
			}
			if _, ok := have[strings.TrimSuffix(c.not, ":")]; c.not != "" && ok {
				t.Errorf("web got the network %s: %v", c.not, have)
			}
		})
	}
}

func TestCandidatesListEveryServiceWithTheReasonItCannotJoin(t *testing.T) {
	compose := "services:\n  host:\n    image: a\n    network_mode: host\n  side:\n    image: a\n    network_mode: service:host\n" +
		"  box:\n    image: a\n    network_mode: container:other\n  ok:\n    image: a\n"
	st, _, _ := newStack(t, compose)
	got, err := Candidates(st)
	if err != nil || len(got) != 4 {
		t.Fatalf("Candidates = %v, %v", got, err)
	}
	for i, want := range []string{"container:other", "network_mode: host", "", "service:host"} {
		c := got[i]
		if want == "" && c.Reason != "" || !strings.Contains(c.Reason, want) || strings.HasPrefix(c.Reason, ErrNotJoinable.Error()) {
			t.Errorf("candidate %d = %+v, want reason with %q and without the error prefix", i, c, want)
		}
	}
	if got[2].Service != "ok" {
		t.Errorf("order = %v", got)
	}
}

// formatOneFile is the file as the releases before format 2 wrote it for one service.
const formatOneFile = "# Kept by qhost, not part of the stack's repository. It joins the service web to the network qhost-proxy-demo that\n" +
	"# it shares with the reverse proxy, and docker compose gets it as its last file. Change it with qhost,\n" +
	"# not by hand: qhost rewrites it when the compose files change.\n" +
	"x-qhost-format: 1\nservices:\n  web:\n    networks:\n      default: {}\n      qhost-proxy-demo:\n        aliases:\n          - web.demo.qhost\n" +
	"networks:\n  qhost-proxy-demo:\n    external: true\n"

func TestFileOfFormat1IsReadKeptAndWrittenAgainForOneService(t *testing.T) {
	st, s, _ := newStack(t, plain)
	formatnumtest.Seed(t, s.path(st), formatOneFile)
	status, err := s.Status(st)
	if err != nil || status.State != StateFile || len(status.Services) != 1 || status.Services[0] != "web" || status.Problem != "" {
		t.Fatalf("Status = %+v, %v", status, err)
	}
	if _, err := s.With(st); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(s.path(st)); string(data) != formatOneFile {
		t.Fatalf("a read of format 1 rewrote the file:\n%s", data)
	}
	// Joining the same service again writes what the earlier releases wrote.
	if err := s.Set(st, "web"); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(s.path(st)); string(data) != formatOneFile {
		t.Fatalf("file:\n%s", data)
	}
	// A second service lifts it to format 2 and keeps the first.
	if err := s.Set(st, "db"); err != nil {
		t.Fatal(err)
	}
	if status, _ := s.Status(st); len(status.Services) != 2 || status.Services[0] != "db" || status.Services[1] != "web" {
		t.Fatalf("Status = %+v", status)
	}
}

func TestSecondServiceKeepsTheFirst(t *testing.T) {
	st, s, _ := newStack(t, plain)
	for _, service := range []string{"web", "db", "web"} {
		if err := s.Set(st, service); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.With(st)
	if err != nil || len(got.ExtraComposeFiles) != 1 {
		t.Fatalf("With = %v, %v", got.ExtraComposeFiles, err)
	}
	data, _ := os.ReadFile(got.ExtraComposeFiles[0])
	for _, want := range []string{"x-qhost-format: 2\n", "x-qhost-joins: [db, web]\n", "- web.demo.qhost", "- db.demo.qhost"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("file lacks %q:\n%s", want, data)
		}
	}
}

func TestLeavingOneServiceKeepsTheOtherAndTheLastRemovesTheFile(t *testing.T) {
	st, s, _ := newStack(t, plain)
	for _, service := range []string{"web", "db"} {
		if err := s.Set(st, service); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.RemoveService(st, "web"); err != nil {
		t.Fatal(err)
	}
	status, _ := s.Status(st)
	if status.State != StateFile || len(status.Services) != 1 || status.Services[0] != "db" {
		t.Fatalf("Status = %+v", status)
	}
	if data, _ := os.ReadFile(s.path(st)); !strings.Contains(string(data), "x-qhost-format: 1\n") || strings.Contains(string(data), "web") {
		t.Fatalf("file:\n%s", data)
	}
	if err := s.RemoveService(st, "web"); !errors.Is(err, ErrNotJoined) {
		t.Fatalf("RemoveService of a service without a join = %v", err)
	}
	if err := s.RemoveService(st, "db"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(s.path(st)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the file of the last service is still there: %v", err)
	}
}

func TestGoneServiceIsReportedAloneAndDoesNotKeepTheOtherOut(t *testing.T) {
	st, s, _ := newStack(t, plain)
	for _, service := range []string{"web", "db"} {
		if err := s.Set(st, service); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(st.Dir, "compose.yaml"), []byte("services:\n  db:\n    image: a\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	status, err := s.Status(st)
	if err != nil || !slices.Equal(status.Broken, []string{"web"}) || !slices.Equal(status.Working(), []string{"db"}) || !strings.Contains(status.Problem, `no service "web"`) {
		t.Fatalf("Status = %+v, %v", status, err)
	}
	got, err := s.With(st)
	if err != nil || len(got.ExtraComposeFiles) != 1 {
		t.Fatalf("With = %v, %v", got.ExtraComposeFiles, err)
	}
	data, _ := os.ReadFile(got.ExtraComposeFiles[0])
	if strings.Contains(string(data), "web.demo.qhost") || !strings.Contains(string(data), "db.demo.qhost") || !strings.Contains(string(data), "x-qhost-joins: [db, web]") {
		t.Fatalf("file:\n%s", data)
	}
}

func TestServiceThatComesBackIsPassedAgain(t *testing.T) {
	st, s, _ := newStack(t, plain)
	for _, service := range []string{"web", "db"} {
		if err := s.Set(st, service); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(st.Dir, "compose.yaml"), []byte("services:\n  db:\n    image: a\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.With(st); err != nil {
		t.Fatal(err)
	}
	// The join of web is still recorded and is passed again.
	if err := os.WriteFile(filepath.Join(st.Dir, "compose.yaml"), []byte(plain), 0o600); err != nil {
		t.Fatal(err)
	}
	got, _ := s.With(st)
	if data, _ := os.ReadFile(got.ExtraComposeFiles[0]); !strings.Contains(string(data), "web.demo.qhost") {
		t.Fatalf("file:\n%s", data)
	}
}
