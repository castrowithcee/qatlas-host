package backuprun

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
)

func TestSettingsRoundTripThroughTheirArguments(t *testing.T) {
	s := NewSettings()
	s.Target = "disk"
	s.Include, s.Exclude = []string{"/data", "/srv/app/*"}, []string{"/home/*/Downloads"}
	got, err := NewSettings().ApplyArgs(s.Args())
	if err != nil {
		t.Fatal(err)
	}
	if got.Target != "" || !slices.Equal(got.Include, s.Include) || !slices.Equal(got.Exclude, s.Exclude) || got.Keep != DefaultKeep() {
		t.Errorf("got %+v from %q", got, s.Args())
	}
	kept, err := s.ApplyArgs([]string{"keep-daily=1", "keep-weekly=0", "keep-monthly=0"})
	if err != nil || kept.Target != "disk" || kept.Include != nil || kept.Keep != (Keep{Daily: 1}) {
		t.Errorf("the lists are not replaced or the target not kept: %+v %v", kept, err)
	}
}

func TestSettingsRefuseUnsafePathsAndRetentions(t *testing.T) {
	keep := []string{"keep-daily=7", "keep-weekly=4", "keep-monthly=12"}
	for _, bad := range [][]string{
		{"include=relative/path"}, {"include=/a/../etc"}, {"include=/a//b"}, {"include=/a/"}, {"include=/srv/a b"},
		{"exclude=/srv/%n"}, {"exclude=/srv/$HOME"}, {"include=/srv/a\nExecStart=/bin/sh"}, {"include=/srv/'a'"},
		{"include=/srv/a\\b"}, {"include=/"}, {"unknown=1"}, {"include"},
	} {
		if _, err := NewSettings().ApplyArgs(append(bad, keep...)); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
	for _, bad := range [][]string{
		{"keep-daily=0", "keep-weekly=0", "keep-monthly=0"}, {"keep-daily=-1", "keep-weekly=4", "keep-monthly=12"},
		{"keep-daily=7", "keep-weekly=4"}, {"keep-daily=7", "keep-daily=7", "keep-weekly=4", "keep-monthly=12"},
		{"keep-daily=x", "keep-weekly=4", "keep-monthly=12"}, {"keep-daily=1000", "keep-weekly=4", "keep-monthly=12"},
	} {
		if _, err := NewSettings().ApplyArgs(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
	many := slices.Clone(keep)
	for i := 0; i <= maxPaths; i++ {
		many = append(many, "include=/srv/a"+strings.Repeat("b", i))
	}
	if _, err := NewSettings().ApplyArgs(many); err == nil {
		t.Error("more paths than allowed were accepted")
	}
}

func TestSettingsFileCarriesItsFormatNumber(t *testing.T) {
	s := NewSettings()
	s.Target = "disk"
	data, err := s.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"format": 1`) {
		t.Errorf("no format number in %s", data)
	}
	p := filepath.Join(t.TempDir(), "backup-regular.json")
	if _, ok, err := ReadSettings(p); ok || err != nil {
		t.Errorf("a missing file: %v %v", ok, err)
	}
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if got, ok, err := ReadSettings(p); !ok || err != nil || got.Target != "disk" || got.Keep != DefaultKeep() {
		t.Errorf("read back %+v %v %v", got, ok, err)
	}
	for _, bad := range []string{`{"target":"disk","keep":{"daily":1}}`, `{"format":2,"keep":{"daily":1}}`} {
		if _, err := ParseSettings([]byte(bad)); !formatnum.Is(err) {
			t.Errorf("%s: %v, want a format error", bad, err)
		}
	}
	for _, bad := range []string{`{"format":1,"keep":{"daily":1},"more":true}`, `{"format":1,"include":["/a b"],"keep":{"daily":1}}`} {
		if _, err := ParseSettings([]byte(bad)); err == nil || errors.Is(err, formatnum.ErrFormat) {
			t.Errorf("%s: %v, want a refusal", bad, err)
		}
	}
}
