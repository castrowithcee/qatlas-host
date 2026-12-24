package profile

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
)

var demoCommit = strings.Repeat("0a", 20)

func TestOriginIsReadBackAndMissingIsNone(t *testing.T) {
	dir := t.TempDir()
	if _, ok, err := ReadOrigin(dir, LayerRole); ok || err != nil {
		t.Fatalf("missing: %v %v", ok, err)
	}
	want := Origin{Path: "hosts/web.yaml", Commit: demoCommit}
	if err := os.WriteFile(filepath.Join(dir, LayerRole.OriginFile()), want.Encode(), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, ok, err := ReadOrigin(dir, LayerRole); !ok || err != nil || got != want {
		t.Fatalf("%+v %v %v", got, ok, err)
	}
	// The record is no profile and does not disturb reading the profiles.
	if eff, err := Load(dir); err != nil || len(eff.Blocks) != 0 || len(Assigned(dir)) != 0 {
		t.Fatalf("%+v %v", eff, err)
	}
}

func TestOriginRefusesAnUnknownFormatAndDamage(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, LayerBase.OriginFile())
	for doc, format := range map[string]bool{
		`{"schema":3,"path":"a.yaml","more":1}`:                  true,
		`{"path":"a.yaml"}`:                                      true,
		`not json`:                                               false,
		`{"schema":1,"path":"../a.yaml","commit":"x"}`:           false,
		`{"schema":1,"path":"a.yaml","commit":"x"}`:              false,
		`{"schema":1,"path":"a.yaml","commit":"x","surplus":""}`: false,
	} {
		if err := os.WriteFile(path, []byte(doc), 0o600); err != nil {
			t.Fatal(err)
		}
		_, ok, err := ReadOrigin(dir, LayerBase)
		var damaged *formatnum.DamagedError
		if ok || formatnum.Is(err) != format || errors.As(err, &damaged) == format {
			t.Errorf("%s: %v %v", doc, ok, err)
		}
	}
}

func TestValidRepoPath(t *testing.T) {
	for _, p := range []string{"web.yaml", "hosts/eu-1/web.yml", "a_b+c" + "@" + "d.yaml"} {
		if !ValidRepoPath(p) {
			t.Errorf("%s was refused", p)
		}
	}
	for _, p := range []string{"", "web.txt", "/web.yaml", "../web.yaml", "a/../web.yaml", "a//web.yaml", ".github/x.yaml", "-x.yaml",
		"a/-x.yaml", "a b.yaml", "a\nb.yaml", "a\x1b.yaml", "a'b.yaml", strings.Repeat("a", 200) + ".yaml"} {
		if ValidRepoPath(p) {
			t.Errorf("%q was accepted", p)
		}
	}
}

func TestCheckStoredRefusesAPasswordWithoutQuotingIt(t *testing.T) {
	if err := CheckStored([]byte("format: 1\nupdates:\n  automatic: true\n")); err != nil {
		t.Fatal(err)
	}
	err := CheckStored([]byte("format: 1\nadmin:\n  user: demo-admin\n  keys: [demo-key]\n  password: demo-secret-value\n"))
	if err == nil || strings.Contains(err.Error(), "demo-secret-value") {
		t.Fatalf("%v", err)
	}
}

func TestDiffMarksEachLine(t *testing.T) {
	got := Diff([]byte("format: 1\na: 1\nb: 2\nc: 3\n"), []byte("format: 1\nb: 2\nx: 9\nc: 3\n"))
	if want := []string{" format: 1", "-a: 1", " b: 2", "+x: 9", " c: 3"}; !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
	if got := Diff([]byte("a\n"), []byte("a\n")); got != nil {
		t.Fatalf("same text: %q", got)
	}
	if got := Diff(nil, []byte("a\nb\n")); !slices.Equal(got, []string{"+a", "+b"}) {
		t.Fatalf("no profile before: %q", got)
	}
	// Too large for the table: the changed part shows as a whole instead of taking the memory for it.
	big := Diff([]byte(strings.Repeat("a\n", 3000)), []byte(strings.Repeat("b\n", 3000)))
	if len(big) != 6000 || big[0] != "-a" || big[5999] != "+b" {
		t.Fatalf("%d lines", len(big))
	}
}
