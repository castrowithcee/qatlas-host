package stationperms

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/formatnum/formatnumtest"
)

var demoKey = "SHA256:" + strings.Repeat("A", 43)

func demo() Permission { return Permission{Station: "desk", Key: demoKey, Group: GroupServices} }

func owner() uint32 { return uint32(os.Getuid()) }

func tempFile(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, "station-permissions.json")
}

func seed(t *testing.T, path, doc string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestChangeWritesWhatReadReturns(t *testing.T) {
	path := tempFile(t)
	if list, err := Read(path, owner()); err != nil || len(list) != 0 {
		t.Fatalf("a missing file: %v, %v", list, err)
	}
	if list, err := Read(filepath.Join(filepath.Dir(path), "missing", "f.json"), owner()); err != nil || len(list) != 0 {
		t.Fatalf("a missing folder: %v, %v", list, err)
	}
	same := func(l []Permission) []Permission { return l }
	if err := Change(path, owner(), same); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a change of nothing wrote a file: %v", err)
	}
	want := []Permission{demo(), {Station: "lab", Key: demoKey, Group: "later-group", Expires: "2030-01-02"}}
	if err := Change(path, owner(), func([]Permission) []Permission { return want }); err != nil {
		t.Fatal(err)
	}
	if list, err := Read(path, owner()); err != nil || !slices.Equal(list, want) {
		t.Fatalf("%v, %v", list, err)
	}
	if err := Change(path, owner(), func([]Permission) []Permission { return nil }); err != nil {
		t.Fatal(err)
	}
	formatnumtest.Unchanged(t, path, "{\n  \"schema\": 1,\n  \"permissions\": []\n}\n")
	twice := func([]Permission) []Permission { return []Permission{demo(), demo()} }
	if err := Change(path, owner(), twice); err == nil {
		t.Fatal("the same permission was written twice")
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(path), ".*")); len(left) != 0 {
		t.Fatalf("temporary files left: %v", left)
	}
}

func TestAFileOfAnotherFormatNumberIsRefusedAndKept(t *testing.T) {
	for name, doc := range formatnumtest.Cases("schema", fileSchema, `"permissions":[]`) {
		t.Run(name, func(t *testing.T) {
			path := tempFile(t)
			seed(t, path, doc)
			_, err := Read(path, owner())
			formatnumtest.Refused(t, err, path)
			formatnumtest.Refused(t, Change(path, owner(), func([]Permission) []Permission { return []Permission{demo()} }), path)
			formatnumtest.Unchanged(t, path, doc)
		})
	}
}

func TestAPermissionOfAnInvitationNamesItsKeyAndHostAndAllowsNothingByItself(t *testing.T) {
	// Repeated letters have the form of a key and are none.
	blob := "AAAAC3NzaC1lZDI1NTE5AAAAI" + strings.Repeat("B", 43)
	want := Permission{Station: "desk", Group: GroupServices, Invitation: blob, Host: demoKey}
	path := tempFile(t)
	if err := Change(path, owner(), func([]Permission) []Permission { return []Permission{want} }); err != nil {
		t.Fatal(err)
	}
	list, err := Read(path, owner())
	if err != nil || !slices.Equal(list, []Permission{want}) {
		t.Fatalf("%v, %v", list, err)
	}
	for _, key := range []string{"", demoKey} {
		if Allowed(list, "desk", key, "service.restart", time.Now()) {
			t.Errorf("allowed for the key %q", key)
		}
	}
	for name, change := range map[string]func(*Permission){
		"no host":           func(p *Permission) { p.Host = "" },
		"a key too":         func(p *Permission) { p.Key = demoKey },
		"another blob":      func(p *Permission) { p.Invitation = "AAAAexample" },
		"host without blob": func(p *Permission) { p.Key, p.Invitation = demoKey, "" },
	} {
		bad := want
		change(&bad)
		if err := Change(path, owner(), func([]Permission) []Permission { return []Permission{bad} }); err == nil {
			t.Errorf("%s: written", name)
		}
	}
}

func TestADamagedFileAllowsNothing(t *testing.T) {
	entry := `{"station":"desk","key":"` + demoKey + `","group":"services"}`
	doc := func(entries string) string { return `{"schema":1,"permissions":[` + entries + `]}` }
	path := tempFile(t)
	seed(t, path, doc(entry))
	if list, err := Read(path, owner()); err != nil || !slices.Equal(list, []Permission{demo()}) {
		t.Fatalf("the control case: %v, %v", list, err)
	}
	for name, bad := range map[string]string{
		"empty":            "",
		"cut off":          doc(entry)[:40],
		"after the end":    doc(entry) + "{}",
		"unknown member":   doc(strings.Replace(entry, `{`, `{"all":true,`, 1)),
		"repeated member":  doc(strings.Replace(entry, `{`, `{"station":"lab",`, 1)),
		"repeated list":    `{"schema":1,"permissions":[],"permissions":[` + entry + `]}`,
		"other spelling":   doc(strings.Replace(entry, `"station"`, `"Station"`, 1)),
		"entry twice":      doc(entry + "," + entry),
		"bad station":      doc(strings.Replace(entry, "desk", "Desk", 1)),
		"no key":           doc(strings.Replace(entry, demoKey, "", 1)),
		"bad expiry":       doc(strings.Replace(entry, `}`, `,"expires":"soon"}`, 1)),
		"expiry past form": doc(strings.Replace(entry, `}`, `,"expires":"2030-02-31"}`, 1)),
		"too large":        doc(entry) + strings.Repeat(" ", maxSize),
	} {
		seed(t, path, bad)
		if list, err := Read(path, owner()); !errors.Is(err, ErrUnusable) || list != nil {
			t.Errorf("%s: %v, %v", name, list, err)
		}
	}
}

func TestAFileOthersCanChangeAllowsNothing(t *testing.T) {
	path := tempFile(t)
	if err := Change(path, owner(), func([]Permission) []Permission { return []Permission{demo()} }); err != nil {
		t.Fatal(err)
	}
	refused := func(name string, uid uint32) {
		t.Helper()
		if list, err := Read(path, uid); err == nil || list != nil {
			t.Errorf("%s: %v, %v", name, list, err)
		}
	}
	refused("another owner", owner()+1)
	for _, mode := range []os.FileMode{0o664, 0o646} {
		_ = os.Chmod(path, mode)
		refused("file "+mode.String(), owner())
	}
	_ = os.Chmod(path, 0o644)
	for _, mode := range []os.FileMode{0o770, 0o757} {
		_ = os.Chmod(filepath.Dir(path), mode)
		refused("folder "+mode.String(), owner())
	}
	_ = os.Chmod(filepath.Dir(path), 0o750)
	if _, err := Read(path, owner()); err != nil {
		t.Fatalf("the control case: %v", err)
	}
	if err := os.Rename(path, path+".real"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(path+".real", path); err != nil {
		t.Fatal(err)
	}
	refused("link", owner())
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}
	refused("folder in its place", owner())
}

func TestAllowed(t *testing.T) {
	now := time.Date(2030, 1, 2, 23, 59, 59, 0, time.UTC)
	dated := demo()
	dated.Expires = "2030-01-02"
	other := demo()
	other.Group = "later-group"
	for name, tc := range map[string]struct {
		list                 []Permission
		station, key, action string
		now                  time.Time
		want                 bool
	}{
		"allowed":              {[]Permission{demo()}, "desk", demoKey, "service.restart", now, true},
		"on its last day":      {[]Permission{dated}, "desk", demoKey, "service.restart", now, true},
		"after its last day":   {[]Permission{dated}, "desk", demoKey, "service.restart", now.Add(time.Second), false},
		"no permission":        {nil, "desk", demoKey, "service.restart", now, false},
		"another station":      {[]Permission{demo()}, "lab", demoKey, "service.restart", now, false},
		"another key":          {[]Permission{demo()}, "desk", "SHA256:" + strings.Repeat("B", 43), "service.restart", now, false},
		"no key":               {[]Permission{{Station: "desk", Group: GroupServices}}, "desk", "", "service.restart", now, false},
		"action of no group":   {[]Permission{demo()}, "desk", demoKey, "service.stop", now, false},
		"group not known here": {[]Permission{other}, "desk", demoKey, "service.restart", now, false},
	} {
		if got := Allowed(tc.list, tc.station, tc.key, tc.action, tc.now); got != tc.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}
