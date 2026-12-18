package displayname

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/formatnum/formatnumtest"
)

func TestRoundTripAndMissingFileMeansNoName(t *testing.T) {
	path := filepath.Join(t.TempDir(), "etc", "display-name.json")
	if n, err := Read(path); n != "" || err != nil {
		t.Fatalf("missing = %q %v", n, err)
	}
	if n, err := Write(path, "  Shop production \n"); err != nil || n != "Shop production" {
		t.Fatalf("write = %q %v", n, err)
	}
	b, _ := os.ReadFile(path)
	info, _ := os.Stat(path)
	if !strings.Contains(string(b), `"schema": 1`) || info.Mode().Perm() != 0o644 {
		t.Fatalf("file = %s, mode %v", b, info.Mode())
	}
	if n, _ := Read(path); n != "Shop production" {
		t.Fatalf("read = %q", n)
	}
	if _, err := Write(path, ""); err != nil {
		t.Fatal(err)
	}
	if n, err := Read(path); n != "" || err != nil {
		t.Fatalf("cleared = %q %v", n, err)
	}
}

func TestParseRefusesWhatIsNotPlainText(t *testing.T) {
	for name, s := range map[string]string{
		"too long": strings.Repeat("a", MaxRunes+1), "newline": "a\nb", "escape": "a\x1b[31m", "tab": "a\tb",
		"line separator": "a\u2028b", "bidi override": "a\u202eb", "invalid utf-8": "a\xffb",
	} {
		if _, err := Parse(s); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	for _, s := range []string{"", "Shop production", strings.Repeat("ä", MaxRunes), `<b> & "q" | 'x'`} {
		if got, err := Parse(s); err != nil || got != s {
			t.Errorf("%q = %q %v", s, got, err)
		}
	}
}

func TestAnUnknownFormatNumberIsRefusedAndKept(t *testing.T) {
	for name, doc := range formatnumtest.Cases("schema", schema, `"name":"Shop"`) {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "etc", "display-name.json")
			formatnumtest.Seed(t, path, doc)
			_, err := Write(path, "Other")
			formatnumtest.Refused(t, err, path)
			formatnumtest.Unchanged(t, path, doc)
		})
	}
}

func TestAnUnusableFileGivesNoNameAndIsKept(t *testing.T) {
	for _, doc := range []string{`{`, `{"schema":1,"name":"a","x":1}`, `{"schema":1,"name":"a\nb"}`, `{"schema":1,"name":" a"}`} {
		path := filepath.Join(t.TempDir(), "etc", "display-name.json")
		formatnumtest.Seed(t, path, doc)
		if got := Reader(path, slog.New(slog.DiscardHandler))(); got != "" {
			t.Fatalf("%s: name = %q", doc, got)
		}
		if _, err := Write(path, "x"); !errors.Is(err, ErrFile) {
			t.Fatalf("%s: write err = %v", doc, err)
		}
		formatnumtest.Unchanged(t, path, doc)
	}
}

func TestLabel(t *testing.T) {
	for _, c := range []struct{ name, host, want string }{
		{"", "srv-4711.example.net", "srv-4711.example.net"},
		{"Shop production", "srv-4711.example.net", "Shop production (srv-4711.example.net)"},
		{"Shop production", "", "Shop production"},
	} {
		if got := Label(c.name, c.host); got != c.want {
			t.Errorf("%v = %q", c, got)
		}
	}
}
