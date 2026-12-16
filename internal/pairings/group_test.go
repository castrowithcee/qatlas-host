package pairings

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func nameOf(p Pairing) string { return p.Address }

func openWith(t *testing.T, addrs ...string) (*Store, string) {
	t.Helper()
	dir := t.TempDir()
	s, err := Open(dir)
	ok(t, err)
	_, err = LoadOrCreateKey(dir)
	ok(t, err)
	for i, a := range addrs {
		ok(t, s.Add(Pairing{Address: a, Port: 22, HostKeyFingerprint: "SHA256:" + a, ID: "id" + string(rune('a'+i))}))
	}
	return s, dir
}

func groupsOf(t *testing.T, s *Store) string {
	t.Helper()
	list, err := s.List()
	ok(t, err)
	var out []string
	for _, p := range list {
		out = append(out, p.Address+"="+p.Group)
	}
	return strings.Join(out, ",")
}

func TestPairingsOfFormat2AreReadAndTakeAGroupInFormat3(t *testing.T) {
	dir := t.TempDir()
	doc := `{"schema":2,"pairings":[{"address":"a","port":22,"host_key_type":"t","host_key_fingerprint":"f","id":"x","role":"read",` +
		`"paired_at":"2030-01-02T03:04:05Z","key_fingerprint":"SHA256:k"}]}`
	path := filepath.Join(dir, File)
	ok(t, os.WriteFile(path, []byte(doc), 0o600))
	s, err := Open(dir)
	ok(t, err)
	if got := groupsOf(t, s); got != "a=" {
		t.Fatalf("list = %s", got)
	}
	if got := readFile(t, dir, File); got != doc {
		t.Fatal("a file of format 2 was written by a read")
	}
	ok(t, s.SetGroup("Family", []string{"a"}, nameOf))
	if got := readFile(t, dir, File); !strings.Contains(got, `"schema": 3`) || !strings.Contains(got, `"group": "Family"`) || !strings.Contains(got, "SHA256:k") {
		t.Fatalf("file = %s", got)
	}
}

func TestAGroupIsNotAllowedBeforeFormat3(t *testing.T) {
	for _, schema := range []string{"1", "2"} {
		dir := t.TempDir()
		doc := `{"schema":` + schema + `,"pairings":[{"address":"a","port":22,"host_key_type":"t","host_key_fingerprint":"f","id":"x","role":"read",` +
			`"paired_at":"2030-01-02T03:04:05Z","group":"Family"}]}`
		ok(t, os.WriteFile(filepath.Join(dir, File), []byte(doc), 0o600))
		s, err := Open(dir)
		ok(t, err)
		if _, err := s.List(); err == nil {
			t.Fatalf("format %s: a group was read", schema)
		}
	}
}

func TestGroupsAreSetClearedAndRenamed(t *testing.T) {
	s, _ := openWith(t, "a", "b", "c")
	ok(t, s.SetGroup(" Family ", []string{"a", "b"}, nameOf))
	if got := groupsOf(t, s); got != "a=Family,b=Family,c=" {
		t.Fatalf("set = %s", got)
	}
	ok(t, s.SetGroup("", []string{"b"}, nameOf))
	ok(t, s.RenameGroup("Family", "Friends"))
	if got := groupsOf(t, s); got != "a=Friends,b=,c=" {
		t.Fatalf("rename = %s", got)
	}
	// A host paired again keeps its group.
	ok(t, s.Add(Pairing{Address: "a", Port: 22, HostKeyFingerprint: "SHA256:a", ID: "new"}))
	if got := groupsOf(t, s); !strings.Contains(got, "a=Friends") {
		t.Fatalf("add = %s", got)
	}
}

func TestAGroupChangeThatIsRefusedChangesNothing(t *testing.T) {
	s, dir := openWith(t, "a", "b")
	ok(t, s.SetGroup("One", []string{"a"}, nameOf))
	ok(t, s.SetGroup("Two", []string{"b"}, nameOf))
	before := readFile(t, dir, File)
	for name, err := range map[string]error{
		"unknown host":  s.SetGroup("Three", []string{"a", "zzz"}, nameOf),
		"empty name":    s.RenameGroup("One", "  "),
		"long name":     s.SetGroup(strings.Repeat("x", MaxGroupName+1), []string{"a"}, nameOf),
		"control char":  s.SetGroup("a\tb", []string{"a"}, nameOf),
		"taken":         s.RenameGroup("One", "Two"),
		"no such group": s.RenameGroup("Nine", "Ten"),
		"no group":      s.RenameGroup("", "Ten"),
	} {
		if err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if !errors.Is(s.RenameGroup("One", "Two"), ErrGroupTaken) || !errors.Is(s.RenameGroup("Nine", "Ten"), ErrNoGroup) ||
		!errors.Is(s.SetGroup("x", []string{"q"}, nameOf), ErrUnknownHost) || !errors.Is(s.SetGroup("\n", []string{"a"}, nameOf), ErrGroupName) {
		t.Fatal("wrong error kind")
	}
	if readFile(t, dir, File) != before {
		t.Fatal("a refused change wrote the file")
	}
}
