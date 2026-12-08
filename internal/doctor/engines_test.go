package doctor

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"

	kit "github.com/castrowithcee/qatlas-kit/doctor"

	"github.com/castrowithcee/qatlas-host/internal/rootless"
)

var engineIDs = []string{"engines-group", "engines-active", "engines-socket"}

// withDocker gives the fixture the group docker and a socket that answers.
func (f *fixture) withDocker() {
	f.t.Helper()
	f.write("/etc/group", []byte("root:x:0:\ndocker:x:991:\n"), 0o644)
	f.env.Dial = func(context.Context, string) error { return nil }
}

func TestNoDockerGroupIsInfoAndTheRestIsUnchecked(t *testing.T) {
	f := newFixture(t)
	f.want("engines-group", kit.SeverityInfo)
	f.want("engines-active", kit.SeverityUnchecked)
	f.want("engines-socket", kit.SeverityUnchecked)
	got, err := f.env.checkDockerGroup(context.Background())
	if err != nil || len(got) != 1 || !strings.Contains(got[0].NextStep, "qhost software install docker") {
		t.Fatalf("the next step does not name the recipe: %+v %v", got, err)
	}
}

func TestHealthySystemEngine(t *testing.T) {
	f := newFixture(t)
	f.withDocker()
	for _, id := range engineIDs {
		f.want(id, kit.SeverityOK)
	}
}

func TestEngineChecksFailForTheirOwnCauseAndOfferNoRepair(t *testing.T) {
	cases := []struct {
		name, id string
		break_   func(f *fixture)
	}{
		{"not active", "engines-active.inactive", func(f *fixture) { f.state = "inactive" }},
		{"socket missing", "engines-socket", func(f *fixture) {
			f.env.Dial = func(context.Context, string) error { return fs.ErrNotExist }
		}},
		{"socket refuses", "engines-socket", func(f *fixture) {
			f.env.Dial = func(context.Context, string) error { return errors.New("connection refused") }
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.withDocker()
			tc.break_(f)
			if got := f.want(tc.id, kit.SeverityError); got.Repair != nil {
				t.Errorf("%s offers a repair: %+v", tc.id, got.Repair)
			}
		})
	}
}

func TestEngineSocketCheckNeedsRootAndSendsNothing(t *testing.T) {
	f := newFixture(t)
	f.withDocker()
	var asked []string
	f.env.Dial = func(_ context.Context, p string) error { asked = append(asked, p); return nil }
	f.root0 = false
	f.want("engines-socket", kit.SeverityUnchecked)
	f.want("engines-active", kit.SeverityOK)
	if len(asked) != 0 {
		t.Fatalf("asked %v without root", asked)
	}
	f.root0 = true
	f.run()
	if len(asked) != 1 || asked[0] != filepath.Join(f.root, "/var/run/docker.sock") {
		t.Errorf("asked %v", asked)
	}
}

func TestRootlessEnginesWithoutAnInstanceAreWarningsForRootOnly(t *testing.T) {
	f := newFixture(t)
	f.withDocker()
	f.setUpInstance()
	scans := 0
	f.env.RootlessScan = func(context.Context) rootless.Scan {
		scans++
		return rootless.Scan{NotChecked: []rootless.NotChecked{
			{Engine: "rootless:alice", Reason: "covered by its instance"},
			{Engine: "rootless:bob", Reason: "the socket is not there"},
		}}
	}
	f.root0 = false
	f.want("engines-rootless", kit.SeverityUnchecked)
	if scans != 0 {
		t.Fatal("a foreign engine was asked without root")
	}
	f.root0 = true
	r := f.run()
	got, ok := r.Find("engines-rootless.rootless-bob")
	if !ok || got.Severity != kit.SeverityWarning || got.Repair != nil || !strings.Contains(got.Cause, "socket") {
		t.Fatalf("%+v (found %v); report %v", got, ok, severities(r))
	}
	if _, ok := r.Find("engines-rootless.rootless-alice"); ok {
		t.Error("the engine of an instance is reported twice")
	}
}
