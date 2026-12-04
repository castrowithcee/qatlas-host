package updates

import (
	"context"
	"reflect"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/registry/registrytest"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

var buildTags = []string{"1.2.3-ls45", "1.2.3-ls46", "1.2.4-ls1", "1.3.0-ls2", "2.0.0-ls1", "2.0.0", "2.1.0-rc1-ls1", "latest"}

func TestPrefixAndBuildInCheckAndPlan(t *testing.T) {
	srv := registrytest.New(t, registrytest.Config{Repos: map[string][]string{
		"demo/build": buildTags,
		"demo/cal":   {"version-v26.09.1", "version-v26.10.0", "v26.10.1", "26.10.2", "version-v27.01.0"},
		"demo/pfx":   {"apache-2.44.0", "apache-2.44.1", "nginx-2.45.0", "2.45.0"},
	}})
	d := detector(srv.URL, anonymous)
	for _, tc := range []struct {
		name, repo, cur, ceiling string
		selected, major          string
		path                     []string
	}{
		{"build update is a patch", "build", "1.2.3-ls45", "patch", "1.2.4-ls1", "2.0.0-ls1", []string{"1.2.3-ls45", "1.2.4-ls1"}},
		{"minor ceiling", "build", "1.2.3-ls45", "minor", "1.3.0-ls2", "2.0.0-ls1", []string{"1.2.3-ls45", "1.3.0-ls2"}},
		{"major ceiling steps through majors", "build", "1.2.3-ls45", "major", "2.0.0-ls1", "", []string{"1.2.3-ls45", "1.3.0-ls2", "2.0.0-ls1"}},
		{"only a higher build", "build", "1.3.0-ls1", "patch", "1.3.0-ls2", "2.0.0-ls1", []string{"1.3.0-ls1", "1.3.0-ls2"}},
		{"calver prefix", "cal", "version-v26.09.1", "minor", "version-v26.10.0", "version-v27.01.0", []string{"version-v26.09.1", "version-v26.10.0"}},
		{"word prefix", "pfx", "apache-2.44.0", "major", "apache-2.44.1", "", []string{"apache-2.44.0", "apache-2.44.1"}},
	} {
		img := imgVar("V", host+"/demo/"+tc.repo, tc.cur)
		it := check(t, d, stackOf("s", tc.ceiling, nil, img))["s"].Items[0]
		if it.Status != engine.UpdateAvailable || it.Selected != tc.selected || it.MajorAvailable != tc.major {
			t.Errorf("%s: check %+v", tc.name, it)
		}
		st := stackOf("s", tc.ceiling, nil, img)
		st.Rules.Update.Major = stacks.MajorStepwise
		got, err := d.Plan(context.Background(), st, "", "", nil)
		var want []engine.VersionStep
		for i := 1; i < len(tc.path); i++ {
			want = append(want, engine.VersionStep{Variable: "V", From: tc.path[i-1], To: tc.path[i]})
		}
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: plan %+v, %v; want %+v", tc.name, got, err, want)
		}
	}
}
