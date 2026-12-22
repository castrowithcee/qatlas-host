package grants

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/formatnum/formatnumtest"
)

var (
	exampleKey = "SHA256:" + strings.Repeat("k", 43)
	otherKey   = "SHA256:" + strings.Repeat("o", 43)
)

func stationGrant(id, action, stack string) control.Grant {
	return control.Grant{Station: id, Key: exampleKey, Action: action, Stack: stack}
}

func opened(t *testing.T, dir string) *Store {
	t.Helper()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

const userGrants = `{"schema":1,"grants":[{"id":"g-0a0a0a0a","user":"example-admin","uid":4100,"action":"stack.restart","stack":"demo-stack","expires":"2999-12-31","created_at":"2030-01-01T00:00:00Z","created_by":1000}]}`

func TestGrantsOfUsersInFormat1StayReadableAndGetTheNewNumber(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, fileName)
	formatnumtest.Seed(t, path, userGrants)
	if err := CheckFormat(dir); err != nil {
		t.Fatal(err)
	}
	s := opened(t, dir)
	list, err := s.List()
	if err != nil || len(list) != 1 || list[0].User != "example-admin" || list[0].Expires != "2999-12-31" || list[0].Station != "" {
		t.Fatalf("list %+v, %v", list, err)
	}
	formatnumtest.Unchanged(t, path, userGrants)
	if _, replaced, err := s.Upsert(stationGrant("desk", "stack.restart", "demo-stack")); err != nil || replaced {
		t.Fatalf("replaced %v, %v", replaced, err)
	}
	data, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(data), `"schema": 2`) {
		t.Fatalf("%s, %v", data, err)
	}
	if again, err := s.List(); err != nil || len(again) != 2 || again[0] != list[0] {
		t.Fatalf("list %+v, %v", again, err)
	}
}

func TestAGrantOfAControlStationInAnyDoubtfulFormMakesTheFileDamaged(t *testing.T) {
	entry := func(fields string) string {
		return `{"id":"g-0a0a0a0a","created_at":"2030-01-01T00:00:00Z","created_by":0,` + fields + `}`
	}
	key := `"key":"` + exampleKey + `"`
	good := entry(`"user":"","uid":0,"action":"stack.restart","stack":"web","station":"desk",` + key)
	for name, doc := range map[string]string{
		"format of users":       `{"schema":1,"grants":[` + good + `]}`,
		"user and station":      `{"schema":2,"grants":[` + entry(`"user":"u","uid":1,"action":"stack.restart","stack":"web","station":"desk",`+key) + `]}`,
		"user ID and station":   `{"schema":2,"grants":[` + entry(`"user":"","uid":1,"action":"stack.restart","stack":"web","station":"desk",`+key) + `]}`,
		"no holder":             `{"schema":2,"grants":[` + entry(`"user":"","uid":0,"action":"stack.restart","stack":"web"`) + `]}`,
		"no key":                `{"schema":2,"grants":[` + entry(`"user":"","uid":0,"action":"stack.restart","stack":"web","station":"desk"`) + `]}`,
		"key without a station": `{"schema":2,"grants":[` + entry(`"user":"","uid":0,"action":"stack.restart","stack":"web",`+key) + `]}`,
		"all stacks of a user":  `{"schema":2,"grants":[` + entry(`"user":"u","uid":1,"action":"","stack":"","all_stacks":true`) + `]}`,
		"all stacks and one":    `{"schema":2,"grants":[` + entry(`"user":"","uid":0,"action":"stack.restart","stack":"web","all_stacks":true,"station":"desk",`+key) + `]}`,
		"no stack":              `{"schema":2,"grants":[` + entry(`"user":"","uid":0,"action":"stack.restart","stack":"","station":"desk",`+key) + `]}`,
		"twice":                 `{"schema":2,"grants":[` + good + `,` + strings.Replace(good, "g-0a0a0a0a", "g-0b0b0b0b", 1) + `]}`,
	} {
		dir := t.TempDir()
		path := filepath.Join(dir, fileName)
		formatnumtest.Seed(t, path, doc)
		if list, err := opened(t, dir).List(); err == nil {
			t.Errorf("%s: read as %+v", name, list)
		}
		formatnumtest.Unchanged(t, path, doc)
	}
	dir := t.TempDir()
	formatnumtest.Seed(t, filepath.Join(dir, fileName), `{"schema":2,"grants":[`+good+`]}`)
	if list, err := opened(t, dir).List(); err != nil || len(list) != 1 {
		t.Errorf("the good form: %+v, %v", list, err)
	}
}

// filled has a grant for two stations and a user on the stack web and one of desk for all stacks.
func filled(t *testing.T) *Store {
	t.Helper()
	s := opened(t, t.TempDir())
	for _, g := range []control.Grant{stationGrant("desk", "stack.restart", "web"), stationGrant("lab", "stack.restart", "web"),
		{Station: "desk", Key: exampleKey, AllStacks: true}, grant("u", 4100, "stack.restart", "web")} {
		if _, replaced, err := s.Upsert(g); err != nil || replaced {
			t.Fatalf("%+v: %v, %v", g, replaced, err)
		}
	}
	return s
}

func TestAGrantOfAControlStationIsReplacedWithItsKey(t *testing.T) {
	next := stationGrant("desk", "stack.restart", "web")
	next.Key = otherKey
	if got, replaced, err := filled(t).Upsert(next); err != nil || !replaced || got.Key != otherKey {
		t.Fatalf("%+v, %v, %v", got, replaced, err)
	}
}

func TestTheGrantsOfAControlStationEndWithItOrWithTheStack(t *testing.T) {
	s := filled(t)
	if gone, err := s.RemoveStations(func(g control.Grant) bool { return g.Station == "desk" }); err != nil || len(gone) != 2 {
		t.Fatalf("gone %+v, %v", gone, err)
	}
	if list, _ := s.List(); len(list) != 2 || list[0].Station != "lab" || list[1].User != "u" {
		t.Fatalf("left %+v", list)
	}
	s = filled(t)
	if gone, err := s.RemoveStack("web"); err != nil || len(gone) != 3 {
		t.Fatalf("gone with the stack %+v, %v", gone, err)
	}
	if list, _ := s.List(); len(list) != 1 || !list[0].AllStacks {
		t.Fatalf("left %+v", list)
	}
}

func TestAGrantOfAControlStationHoldsForItsKeyOnly(t *testing.T) {
	now := time.Date(2031, 1, 1, 0, 0, 0, 0, time.UTC)
	key, coupling := exampleKey, ""
	known := Known{Stack: func(s string) bool { return s == "web" }, User: func(uint32) (string, bool) { return "", true }, Station: func(id string) (string, string) {
		if id != "desk" {
			return "", ""
		}
		return key, coupling
	}}
	g := stationGrant("desk", "stack.restart", "web")
	want := func(name string, g control.Grant, reason string) {
		t.Helper()
		if got := Invalid(g, now, known); got != reason {
			t.Errorf("%s: %q, want %q", name, got, reason)
		}
	}
	want("valid", g, "")
	want("other stack", stationGrant("desk", "stack.restart", "gone"), control.GrantStackMissing)
	want("all stacks", control.Grant{Station: "desk", Key: exampleKey, AllStacks: true}, "")
	want("not coupled", stationGrant("lab", "stack.restart", "web"), control.GrantNotCoupled)
	coupling = "second"
	want("coupled again with the same key", g, control.GrantNotCoupled)
	g.Coupling = "second"
	want("made for the new coupling", g, "")
	key = otherKey
	want("other key", g, control.GrantKeyChanged)
	g.Expires = "2030-12-31"
	want("expired", g, control.GrantExpired)
}
