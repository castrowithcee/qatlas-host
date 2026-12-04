package stacks

import (
	"regexp"
	"testing"
)

const wholeRef = "${DB_IMAGE:-registry.example.test/demo/db:11.8.3-noble}"

func TestResolveImagesTakesAWholeImageVariableForAVersionVariable(t *testing.T) {
	cases := []struct {
		name, ref string
		env       map[string]string
		value     string
		source    string
	}{
		{"default", wholeRef, nil, "11.8.3-noble", SourceDefault},
		{"from env", wholeRef, map[string]string{"DB_IMAGE": "registry.example.test/demo/db:12.0.1"}, "12.0.1", SourceEnv},
		{"empty env, colon default", wholeRef, map[string]string{"DB_IMAGE": ""}, "11.8.3-noble", SourceDefault},
		{"no colon, default", "${DB_IMAGE-registry.example.test/demo/db:1.0.1}", nil, "1.0.1", SourceDefault},
	}
	for _, c := range cases {
		vars, found := resolveImages([]rawImage{{"db", c.ref}}, c.env)
		want := ImageVar{Service: "db", Image: "registry.example.test/demo/db", Var: "DB_IMAGE", Value: c.value, Source: c.source, Whole: true, Default: c.value}
		if c.source == SourceEnv {
			want.Default = "11.8.3-noble"
		}
		if len(found) != 0 || len(vars) != 1 || vars[0] != want {
			t.Errorf("%s: vars %+v findings %+v", c.name, vars, found)
		}
	}
}

func TestResolveImagesReportsAWholeImageVariableThatIsNotOne(t *testing.T) {
	cases := []struct {
		name, ref string
		env       map[string]string
		kind      string
		image     string
	}{
		{"other repository in env", wholeRef, map[string]string{"DB_IMAGE": "other/db:1.0.2"}, FindingDefaultImage, "other/db:1.0.2"},
		{"no tag in env", wholeRef, map[string]string{"DB_IMAGE": "registry.example.test/demo/db"}, FindingDefaultImage, "registry.example.test/demo/db"},
		{"empty env, no colon", "${DB_IMAGE-registry.example.test/demo/db:1.0.1}", map[string]string{"DB_IMAGE": ""}, FindingDefaultImage, ""},
		{"floating default", "${DB_IMAGE:-demo/db:latest}", nil, FindingFloatingTag, "demo/db"},
		{"no tag after resolving", "registry.example.test/demo/${NAME:-db}", nil, FindingFloatingTag, "registry.example.test/demo/${NAME:-db}"},
		{"no default", "${DB_IMAGE}", nil, FindingFloatingTag, "${DB_IMAGE}"},
		{"no default, value in env", "${DB_IMAGE}", map[string]string{"DB_IMAGE": "demo/db:1.0.1"}, FindingDefaultImage, "demo/db:1.0.1"},
		{"default without tag", "${DB_IMAGE:-demo/db}", nil, FindingFloatingTag, "${DB_IMAGE:-demo/db}"},
	}
	for _, c := range cases {
		_, found := resolveImages([]rawImage{{"db", c.ref}}, c.env)
		if len(found) != 1 || found[0].Kind != c.kind || found[0].Image != c.image {
			t.Errorf("%s: findings %+v", c.name, found)
		}
	}
	// Only the floating default keeps its version variable.
	if vars, _ := resolveImages([]rawImage{{"db", "${DB_IMAGE:-demo/db:latest}"}}, nil); len(vars) != 1 {
		t.Errorf("floating default: vars %+v", vars)
	}
	if vars, _ := resolveImages([]rawImage{{"db", wholeRef}}, map[string]string{"DB_IMAGE": "other/db:1"}); len(vars) != 0 {
		t.Errorf("other repository: vars %+v", vars)
	}
}

func TestResolveWholeImageSaysWhetherDefaultsAloneGiveIt(t *testing.T) {
	if _, d := resolveWholeImage(wholeRef, nil); !d {
		t.Error("a default alone must say so")
	}
	if _, d := resolveWholeImage(wholeRef, map[string]string{"DB_IMAGE": "x:1"}); d {
		t.Error("a value from .env is no default")
	}
}

func TestUnusedRulesSeesAWholeImageVariable(t *testing.T) {
	vars, _ := resolveImages([]rawImage{{"db", wholeRef}}, nil)
	rules := &Rules{}
	rules.Update.Tags = map[string]*regexp.Regexp{"DB_IMAGE": regexp.MustCompile(`^11\.`), "OTHER": regexp.MustCompile(`.`)}
	got := unusedRules(rules, vars)
	if len(got) != 1 || got[0].Variable != "OTHER" {
		t.Errorf("unused rules = %+v", got)
	}
}
