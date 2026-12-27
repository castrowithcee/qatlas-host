package toolrelease_test

import (
	"bytes"
	"context"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/castrowithcee/qatlas-host/internal/host/toolrelease"
	"github.com/castrowithcee/qatlas-host/internal/host/toolrelease/toolreleasetest"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

const accounts = "root:x:0:0::/root:/bin/sh\ndaemon:x:1:1::/usr/sbin:/usr/sbin/nologin\n" +
	"ada:x:1001:1001::/home/ada:/bin/sh\nben:x:1002:1002::/home/ben:/bin/sh\nshared:x:1003:1003::/:/bin/sh\n"

func hostFS(admins string) fstest.MapFS {
	return fstest.MapFS{"etc/passwd": {Data: []byte(accounts)},
		"etc/group": {Data: []byte("root:x:0:\nsudo:x:27:" + admins + "\nada:x:1001:\ntests:x:2000:ben\nben:x:1002:\n")}}
}

func TestResolveFindsTheUserAndRefusesEveryOther(t *testing.T) {
	rel := recipe.Release{Program: "demotool", UserSetting: "user"}
	for name, c := range map[string]struct {
		user   string
		acting int
		admins string
		want   string
	}{
		"named":                      {"ben", 1001, "ada", "ben"},
		"the person behind sudo":     {"", 1002, "ada", "ben"},
		"root, one administrator":    {"", 0, "ada", "ada"},
		"root, two administrators":   {"", 0, "ada,ben", ""},
		"root, no administrator":     {"", 0, "", ""},
		"root named":                 {"root", 1001, "ada", ""},
		"a system account":           {"daemon", 1001, "ada", ""},
		"a home that is no own one":  {"shared", 1001, "ada", ""},
		"unknown":                    {"eve", 1001, "ada", ""},
		"unknown behind sudo":        {"", 4711, "ada", ""},
		"a system account with sudo": {"", 1, "ada", ""},
	} {
		got, err := toolrelease.Resolve(toolrelease.Accounts(hostFS(c.admins)), rel, c.user, c.acting)
		if (err == nil) != (c.want != "") || got.User != c.want {
			t.Errorf("%s: %+v %v", name, got, err)
		}
		if got.User == "ben" && (got.Prefix != "/home/ben/.local" || got.UID != 1002 || got.GID != 1002 || !slices.Equal(got.Groups, []uint32{2000, 1002})) {
			t.Errorf("%s: %+v", name, got)
		}
	}
	if got, err := toolrelease.Resolve(toolrelease.Accounts(hostFS("")), recipe.Release{Program: "demotool"}, "", 0); err != nil || got.Prefix != "/usr/local" || got.Home != "" {
		t.Errorf("whole host: %+v %v", got, err)
	}
}

func TestFetchTakesTheNewestStableRelease(t *testing.T) {
	s := toolreleasetest.New(t)
	fetch := func(version, want string) {
		t.Helper()
		f, err := toolrelease.Fetch(t.Context(), s.Release(), version)
		if want == "" && err == nil || want != "" && (err != nil || f.Version != want || len(f.Sums) != 2) {
			t.Fatalf("%s: %q %v", version, f.Version, err)
		}
	}
	fetch("", "")
	s.Publish(t, "v0.9.0-rc.1", nil)
	s.Publish(t, "v0.9.0-rc.2", nil)
	fetch("", "v0.9.0-rc.2")
	s.Publish(t, "v0.8.0", nil)
	s.Publish(t, "v0.8.1", nil)
	fetch("", "v0.8.1")
	fetch("v0.8.0", "v0.8.0")
	fetch("v7.0.0", "")
}

func TestFetchRefusesWhatIsNotSignedOrNotTheSignedArchive(t *testing.T) {
	for name, c := range map[string]struct {
		change func(map[string][]byte)
		text   string
	}{
		"checksums changed": {func(a map[string][]byte) { a["checksums.txt"] = append(a["checksums.txt"], '\n') }, "verify release"},
		"no signature":      {func(a map[string][]byte) { a["checksums.txt.sig"] = nil }, "verify release"},
		"archive changed": {func(a map[string][]byte) {
			for n := range a {
				if strings.HasSuffix(n, ".tar.gz") {
					a[n] = append(bytes.Clone(a[n]), 0)
				}
			}
		}, "archive checksum does not match"},
	} {
		s := toolreleasetest.New(t)
		s.Publish(t, "v1.0.0", c.change)
		if f, err := toolrelease.Fetch(t.Context(), s.Release(), ""); err == nil || !strings.Contains(err.Error(), c.text) || f.Archive != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	// A release that another key signed.
	s, other := toolreleasetest.New(t), toolreleasetest.New(t)
	other.Publish(t, "v1.0.0", nil)
	if _, err := toolrelease.Fetch(t.Context(), s.Release(), ""); err == nil || !strings.Contains(err.Error(), "verify release") {
		t.Errorf("another key: %v", err)
	}
	rel := other.Release()
	rel.Namespace = "other-release"
	if _, err := toolrelease.Fetch(t.Context(), rel, ""); err == nil || !strings.Contains(err.Error(), "verify release") {
		t.Errorf("another namespace: %v", err)
	}
}

// place is a target in a temporary home that belongs to whoever runs the test.
func place(t *testing.T) toolrelease.Target {
	home := t.TempDir()
	return toolrelease.Target{User: "ada", Home: home, Prefix: filepath.Join(home, ".local"), UID: os.Geteuid()}
}

func write(t *testing.T, p, body string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), mode); err != nil {
		t.Fatal(err)
	}
}

func TestInstallAndRemoveTouchOnlyTheFilesOfTheTool(t *testing.T) {
	s, at := toolreleasetest.New(t), place(t)
	s.Publish(t, "v1.0.0", nil)
	rel := s.Release()
	before, err := toolrelease.Look(t.Context(), at, rel)
	if err != nil || len(before.Files) != 0 || len(before.Missing) != 5 || before.Version != "" {
		t.Fatalf("%+v %v", before, err)
	}
	f, err := toolrelease.Fetch(t.Context(), rel, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := toolrelease.Install(t.Context(), at, rel, f.Archive); err != nil {
		t.Fatal(err)
	}
	rep, err := toolrelease.Look(t.Context(), at, rel)
	if err != nil || !maps.Equal(rep.Files, f.Sums) || rep.Version != "v1.0.0" || len(rep.Missing) != 0 {
		t.Fatalf("%+v %v", rep, err)
	}
	if info, err := os.Stat(at.Program(rel)); err != nil || info.Mode().Perm() != 0o755 {
		t.Fatalf("%v %v", info, err)
	}
	if _, err := os.Stat(filepath.Join(at.Prefix, "share/doc")); err == nil {
		t.Fatal("a file that the recipe does not name was unpacked")
	}
	removeBesideAnotherTool(t, at, rel, rep.Files, before.Missing)
}

func removeBesideAnotherTool(t *testing.T, at toolrelease.Target, rel recipe.Release, sums map[string]string, dirs []string) {
	t.Helper()
	other := filepath.Join(at.Prefix, "bin/other")
	write(t, other, "mine", 0o755)
	if err := toolrelease.Remove(t.Context(), at, rel, sums, dirs); err != nil {
		t.Fatal(err)
	}
	left, err := os.ReadDir(at.Prefix)
	if err != nil || len(left) != 1 || left[0].Name() != "bin" {
		t.Fatalf("%v %v", left, err)
	}
	if _, err := os.Stat(other); err != nil {
		t.Fatal(err)
	}
}

func TestAFileThatIsThereIsNeverOverwrittenOrRemoved(t *testing.T) {
	s, at := toolreleasetest.New(t), place(t)
	s.Publish(t, "v1.0.0", nil)
	rel := s.Release()
	f, err := toolrelease.Fetch(t.Context(), rel, "")
	if err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "outside")
	write(t, outside, "outside", 0o600)
	if err := os.MkdirAll(filepath.Join(at.Prefix, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, at.Program(rel)); err != nil {
		t.Fatal(err)
	}
	// The name a file has while it is written, which the user can take too.
	if err := os.Symlink(outside, filepath.Join(at.Prefix, "bin/.demotool.qhost-new")); err != nil {
		t.Fatal(err)
	}
	if err := toolrelease.Install(t.Context(), at, rel, f.Archive); err != nil {
		t.Fatal(err)
	}
	rep, err := toolrelease.Look(t.Context(), at, rel)
	if sum, there := rep.Files["bin/demotool"]; err != nil || !there || sum != "" || rep.Version != "" {
		t.Fatalf("%+v %v", rep, err)
	}
	for _, sum := range []string{"", f.Sums["bin/demotool"]} {
		if err := toolrelease.Remove(t.Context(), at, rel, map[string]string{"bin/demotool": sum}, nil); err == nil {
			t.Fatal("a link was removed")
		}
	}
	if data, _ := os.ReadFile(outside); string(data) != "outside" {
		t.Fatalf("the target of the link holds %q", data)
	}
}

func TestLookTakesOnlyTheVersionOfTheTool(t *testing.T) {
	s := toolreleasetest.New(t)
	rel := s.Release()
	for body, want := range map[string]string{
		toolreleasetest.Program("v1.2.3"):                          "v1.2.3",
		toolreleasetest.Program("v1.2.3-rc.1"):                     "v1.2.3-rc.1",
		toolreleasetest.Program("dev"):                             "dev",
		toolreleasetest.Program("v1.2.3 \x1b[31m"):                 "",
		"#!/bin/sh\necho othertool v1.2.3\n":                       "",
		"#!/bin/sh\necho demotool v1.2.3\nexit 1\n":                "",
		"#!/bin/sh\necho demotool v1.2.3; yes | head -c 5000000\n": "v1.2.3",
		"not a program": "",
	} {
		at := place(t)
		write(t, at.Program(rel), body, 0o755)
		if rep, err := toolrelease.Look(t.Context(), at, rel); err != nil || rep.Version != want {
			t.Errorf("%q: %q %v", body, rep.Version, err)
		}
	}
}

func TestLookSeesTheServiceAndRefusesTheHomeOfAnother(t *testing.T) {
	s, at := toolreleasetest.New(t), place(t)
	if err := os.MkdirAll(filepath.Join(at.Home, ".config/systemd/user/default.target.wants"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/nowhere", filepath.Join(at.Home, ".config/systemd/user/default.target.wants/demotool.service")); err != nil {
		t.Fatal(err)
	}
	if rep, err := toolrelease.Look(t.Context(), at, s.Release()); err != nil || !rep.Unit {
		t.Fatalf("%+v %v", rep, err)
	}
	if os.Geteuid() != 0 {
		at.Home = "/"
		if _, err := toolrelease.Look(t.Context(), at, s.Release()); err == nil {
			t.Fatal("the home of root was accepted")
		}
	}
}

func TestServeInputReadsTheJobAndTheArchive(t *testing.T) {
	s, at := toolreleasetest.New(t), place(t)
	s.Publish(t, "v1.0.0", nil)
	f, err := toolrelease.Fetch(t.Context(), s.Release(), "")
	if err != nil {
		t.Fatal(err)
	}
	head, err := json.Marshal(toolrelease.Request{Job: "install", Home: at.Home, Prefix: at.Prefix, Program: "demotool", Entries: toolrelease.Entries(s.Release())})
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := toolrelease.ServeInput(context.Background(), bytes.NewReader(slices.Concat(head, []byte("\n"), f.Archive)), &out); err != nil {
		t.Fatal(err)
	}
	var rep toolrelease.Report
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil || !maps.Equal(rep.Files, f.Sums) || rep.Version != "v1.0.0" {
		t.Fatalf("%s %v", out.String(), err)
	}
	for _, in := range []string{"", "{}\n", `{"job":"look","prefix":"relative","entries":["x"]}` + "\n", `{"job":"erase","prefix":"/x","entries":["x"]}` + "\n", `{"unknown":1}` + "\n"} {
		if err := toolrelease.ServeInput(context.Background(), strings.NewReader(in), &out); err == nil {
			t.Errorf("%q was accepted", in)
		}
	}
}
