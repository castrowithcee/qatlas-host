package hostchange

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/profile"
)

var (
	demoCommit  = strings.Repeat("0a", 20)
	demoCommit2 = strings.Repeat("1b", 20)
)

func (w *fwWorld) wantLayer(t *testing.T, l profile.Layer, text string, origin profile.Origin) {
	t.Helper()
	if data, _ := os.ReadFile(w.profilePath(l)); string(data) != text {
		t.Errorf("the profile holds %q, want %q", data, text)
	}
	got, ok, err := profile.ReadOrigin(w.path(profile.Dir), l)
	if err != nil || got != origin || ok != (origin != profile.Origin{}) {
		t.Errorf("origin %+v %v %v, want %+v", got, ok, err, origin)
	}
}

func applied(t *testing.T, res Result, err error) string {
	t.Helper()
	if err != nil || res.Entry.Result != ResultApplied {
		t.Fatalf("%v %+v", err, res.Entry)
	}
	return res.Entry.ID
}

func TestProfileTakeRecordsTheOriginAndUndoPutsBothBack(t *testing.T) {
	w, r := newProfileFixture(t)
	first, second := profile.Origin{Path: "hosts/web.yaml", Commit: demoCommit}, profile.Origin{Path: "hosts/web.yaml", Commit: demoCommit2}
	take := func(o profile.Origin, text string) string {
		res, err := r.Apply(t.Context(), ActionProfileTake, []string{"role", o.Path, o.Commit}, []byte(text))
		if err == nil && (!res.Entry.Reversible || !strings.Contains(res.Entry.Sentence, o.Commit)) {
			t.Errorf("%+v", res.Entry)
		}
		return applied(t, res, err)
	}
	firstID := take(first, demoProfile)
	w.wantLayer(t, profile.LayerRole, demoProfile, first)
	secondID := take(second, demoProfile2)
	w.wantLayer(t, profile.LayerRole, demoProfile2, second)

	res, err := r.Undo(t.Context(), secondID)
	applied(t, res, err)
	w.wantLayer(t, profile.LayerRole, demoProfile, first)
	if st, err := os.Stat(w.path(profile.Dir + "/" + profile.LayerRole.OriginFile())); err != nil || st.Mode().Perm()&0o007 != 0 {
		t.Errorf("origin file: %v %v", st, err)
	}
	res, err = r.Undo(t.Context(), firstID)
	applied(t, res, err)
	if _, err := os.Stat(w.path(profile.Dir)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the folder the change made is still there: %v", err)
	}
}

func TestProfileAssignAndUnassignRemoveTheOriginAndUndoPutsItBack(t *testing.T) {
	w, r := newProfileFixture(t)
	o := profile.Origin{Path: "web.yaml", Commit: demoCommit}
	res, err := r.Apply(t.Context(), ActionProfileTake, []string{"role", o.Path, o.Commit}, []byte(demoProfile))
	applied(t, res, err)
	for _, c := range []struct {
		action, after string
		content       []byte
	}{{ActionProfileAssign, demoProfile2, []byte(demoProfile2)}, {ActionProfileUnassign, "", nil}} {
		res, err := r.Apply(t.Context(), c.action, []string{"role"}, c.content)
		id := applied(t, res, err)
		w.wantLayer(t, profile.LayerRole, c.after, profile.Origin{})
		res, err = r.Undo(t.Context(), id)
		applied(t, res, err)
		w.wantLayer(t, profile.LayerRole, demoProfile, o)
	}
}

func TestProfileTakeRefusesForeignPathsCommitsAndContent(t *testing.T) {
	w, r := newProfileFixture(t)
	for name, c := range map[string]struct {
		args []string
		text string
	}{
		"no commit":     {[]string{"role", "web.yaml"}, demoProfile},
		"short commit":  {[]string{"role", "web.yaml", "0a0a0a0"}, demoProfile},
		"path outside":  {[]string{"role", "../web.yaml", demoCommit}, demoProfile},
		"control chars": {[]string{"role", "web\x1b.yaml", demoCommit}, demoProfile},
		"password":      {[]string{"role", "web.yaml", demoCommit}, "format: 1\nadmin:\n  user: demo-admin\n  keys: [demo-key]\n  password: demo-secret-value\n"},
	} {
		var ae *ArgumentError
		if _, err := r.Apply(t.Context(), ActionProfileTake, c.args, []byte(c.text)); !errors.As(err, &ae) || strings.Contains(err.Error(), "demo-secret-value") {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := os.Stat(w.path(profile.Dir)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a refused profile left the folder: %v", err)
	}
}

func TestProfileActionsLeaveAnOriginOfAnUnknownFormat(t *testing.T) {
	w, r := newProfileFixture(t)
	res, err := r.Apply(t.Context(), ActionProfileAssign, []string{"role"}, []byte(demoProfile))
	applied(t, res, err)
	path, doc := w.path(profile.Dir+"/"+profile.LayerRole.OriginFile()), `{"schema":2}`
	if err := os.WriteFile(path, []byte(doc), 0o640); err != nil {
		t.Fatal(err)
	}
	for action, args := range map[string][]string{ActionProfileAssign: {"role"}, ActionProfileUnassign: {"role"}, ActionProfileTake: {"role", "web.yaml", demoCommit}} {
		var ref *RefusedError
		if _, err := r.Apply(t.Context(), action, args, []byte(demoProfile2)); !errors.As(err, &ref) {
			t.Errorf("%s: %v", action, err)
		}
	}
	if data, _ := os.ReadFile(path); string(data) != doc {
		t.Errorf("the record changed: %s", data)
	}
	if data, _ := os.ReadFile(w.profilePath(profile.LayerRole)); string(data) != demoProfile {
		t.Errorf("the profile changed: %s", data)
	}
}

func TestProfileUnassignOfAnEarlierVersionIsStillUndone(t *testing.T) {
	w, r := newProfileFixture(t)
	res, err := r.Apply(t.Context(), ActionProfileAssign, []string{"role"}, []byte(demoProfile))
	applied(t, res, err)
	st, err := captureRemove(w.profilePath(profile.LayerRole), false)
	if err != nil {
		t.Fatal(err)
	}
	prev, _ := json.Marshal(st)
	plan, err := ProfileHost{Root: w.root}.inverseUnassign(prev)
	if err != nil || len(plan.Commands) != 1 || plan.Commands[0].Argv[1] != w.profilePath(profile.LayerRole) {
		t.Fatalf("%v %+v", err, plan)
	}
}
