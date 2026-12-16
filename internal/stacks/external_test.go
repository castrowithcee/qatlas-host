package stacks

import (
	"errors"
	"slices"
	"testing"
)

func TestExternalVolumesOfAStackThatIsGone(t *testing.T) {
	const decl = "volumes:\n  db: {}\n  media:\n    external: true\n  share:\n    external: true\n    name: ${SHARE}\n"
	reader := func(files map[string]string) func(string) ([]byte, error) {
		return func(name string) ([]byte, error) {
			if body, ok := files[name]; ok {
				return []byte(body), nil
			}
			return nil, nil
		}
	}
	for name, c := range map[string]struct {
		files    map[string]string
		settings string
		want     []string
		known    bool
	}{
		"default files": {map[string]string{"compose.yaml": decl, ".env": "SHARE=nas\n", "compose.override.yaml": "volumes:\n  db:\n    external: true\n"}, "", []string{"db", "media", "nas"}, true},
		"env list":      {map[string]string{"a.yml": decl, ".env": "SHARE=nas\nCOMPOSE_FILE=a.yml\n"}, "", []string{"media", "nas"}, true},
		"settings list": {map[string]string{"b.yml": "services: {}\n"}, "version: 2\ncompose:\n  files: [b.yml]\n", nil, true},
		"unset name":    {map[string]string{"compose.yaml": decl}, "", nil, false},
		"variable flag": {map[string]string{"compose.yaml": "volumes:\n  db:\n    external: ${X}\n"}, "", nil, false},
		"include":       {map[string]string{"compose.yaml": "include: [other.yaml]\n"}, "", nil, false},
		"no file":       {nil, "", nil, false},
		"missing file":  {map[string]string{".env": "COMPOSE_FILE=a.yml\n"}, "", nil, false},
	} {
		var settings []byte
		if c.settings != "" {
			settings = []byte(c.settings)
		}
		got, known := ExternalVolumes(reader(c.files), settings)
		slices.Sort(got)
		if known != c.known || (known && !slices.Equal(got, c.want)) {
			t.Errorf("%s: %v, %v; want %v, %v", name, got, known, c.want, c.known)
		}
	}
	if _, known := ExternalVolumes(func(string) ([]byte, error) { return nil, errors.New("gone") }, nil); known {
		t.Error("an unreadable history counts as known")
	}
}
