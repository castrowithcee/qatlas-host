package stacks

import "testing"

func TestResolveImagesResolvesAWholeImageVariable(t *testing.T) {
	const ref = "${DB_IMAGE:-registry.example.test/demo/db:11.8.3-noble}"
	cases := []struct {
		name, ref string
		env       map[string]string
		kind      string
		image     string
	}{
		{"default", ref, nil, FindingDefaultImage, "registry.example.test/demo/db:11.8.3-noble"},
		{"from env", ref, map[string]string{"DB_IMAGE": "registry.example.test/demo/db:12.0.1"}, FindingDefaultImage, "registry.example.test/demo/db:12.0.1"},
		{"no tag after resolving", "registry.example.test/demo/${NAME:-db}", nil, FindingFloatingTag, "registry.example.test/demo/${NAME:-db}"},
		{"no default", "${DB_IMAGE}", nil, FindingFloatingTag, "${DB_IMAGE}"},
	}
	for _, c := range cases {
		vars, found := resolveImages([]rawImage{{"db", c.ref}}, c.env)
		if len(vars) != 0 || len(found) != 1 || found[0].Kind != c.kind || found[0].Image != c.image {
			t.Errorf("%s: vars %+v findings %+v", c.name, vars, found)
		}
	}
	if _, d := resolveWholeImage(ref, nil); !d {
		t.Error("a default alone must say so")
	}
	if _, d := resolveWholeImage(ref, map[string]string{"DB_IMAGE": "x:1"}); d {
		t.Error("a value from .env is no default")
	}
}
