package profilehost

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/areas"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
)

func TestAreasAreAtLeastTheNamedOnes(t *testing.T) {
	const off, on = `{"schema":1,"areas":{"deploy":false}}`, `{"schema":1,"areas":{"deploy":true,"control":true}}`
	deploy := []string{areas.Deploy}
	step := func(args ...string) []profile.AreaNeed {
		return []profile.AreaNeed{{Area: areas.Deploy, Step: profile.Step{Action: hostchange.ActionAreaOn, Args: args}}}
	}
	for name, c := range map[string]struct {
		file            string
		present, docker bool
		wanted          []string
		needs           []profile.AreaNeed
	}{
		"off":               {off, true, true, deploy, step(areas.Deploy)},
		"on":                {on, false, false, deploy, nil},
		"on by its service": {"", true, true, deploy, nil},
		"on and not named":  {on, true, true, nil, nil},
		"without a service": {"", false, true, deploy, step(areas.Deploy, hostchange.OptionEnableDeploy)},
		"without service and docker": {off, false, false, deploy,
			[]profile.AreaNeed{{Area: areas.Deploy, NoDocker: true}}},
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "areas.json")
			if c.file != "" {
				if err := os.WriteFile(path, []byte(c.file), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			plan, err := readAreas(Areas{File: path, Present: func() bool { return c.present }, Docker: func() bool { return c.docker }})
			if err != nil {
				t.Fatal(err)
			}
			if needs, err := plan(c.wanted); err != nil || !reflect.DeepEqual(needs, c.needs) {
				t.Fatalf("needs %+v, %v", needs, err)
			}
		})
	}
	plan, err := readAreas(Areas{File: filepath.Join(t.TempDir(), "areas.json")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := plan([]string{"demo-unknown"}); err == nil {
		t.Error("an unknown area was planned")
	}
}
