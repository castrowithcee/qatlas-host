package recipes

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

func TestSettingsForAnotherHost(t *testing.T) {
	for _, c := range []struct {
		name      string
		settings  []string
		configure bool
		want      string
	}{
		{"traefik", []string{"acme-email=ops.example.com"}, false, "cannot be proposed with these settings"},
		{"traefik", nil, false, ""},
		{"traefik", []string{"acme-email="}, true, ""},
		{"traefik", nil, true, "back to their defaults"},
		{"traefik", []string{"acme-email=", "stack-labels=on"}, true, ""},
		{"tmux", nil, true, ""},
		{"netbird", []string{"setup-key=invented"}, false, "is secret"},
		{"netbird", []string{"colour=blue"}, false, "has no setting"},
		{"traefik", []string{"--enable-deploy"}, false, "option"},
		{"traefik", []string{"acme-email"}, false, "key=value"},
		{"traefik", []string{"acme-email=", "acme-email="}, false, "twice"},
		{"crowdsec", nil, false, "makes a key"},
		{"crowdsec", []string{"bantime=4h"}, true, ""},
		{"demo-unknown", nil, false, ""},
		{"demo-unknown", []string{"key=value"}, false, "does not know"},
	} {
		err := CheckElsewhereSettings(c.name, c.settings, c.configure)
		if (err == nil) != (c.want == "") || err != nil && (!strings.Contains(err.Error(), c.want) || strings.Contains(err.Error(), "invented")) {
			t.Errorf("%s %q %v: %v", c.name, c.settings, c.configure, err)
		}
	}
	for _, s := range ElsewhereFields("netbird", false) {
		if s.Secret() {
			t.Errorf("secret field %s", s.Key)
		}
	}
	if len(ElsewhereFields("netbird", true)) == 0 || len(ElsewhereFields("demo-unknown", false)) != 0 {
		t.Error("fields")
	}
	if n := len(ElsewhereFields("traefik", false)); n != 2 || len(ElsewhereFields("traefik", true)) != 1 || KeptElsewhere("traefik")[0] != recipe.StackLabels {
		t.Error("the setup of Traefik on another host names a setting whose value there is not known")
	}
}

func TestElsewhereSaysWhatIsAccepted(t *testing.T) {
	for _, name := range append(Default().Names(), "demo-unknown") {
		install, configure := Elsewhere(name)
		if _, known := Default().Get(name); known && install != (CheckElsewhereSettings(name, nil, false) == nil) || !known && install {
			t.Errorf("%s: install %v", name, install)
		}
		var all []string
		for _, s := range ElsewhereFields(name, true) {
			all = append(all, s.Key+"="+s.Default)
		}
		if configure != (len(all) > 0) || configure && CheckElsewhereSettings(name, all, true) != nil {
			t.Errorf("%s: configure %v with %q", name, configure, all)
		}
	}
}

func TestARequiredSettingOrSecretForAnotherHost(t *testing.T) {
	rec := recipe.Recipe{Name: "demo", Settings: []recipe.Setting{{Key: "domain", Kind: tui.FieldText, Required: true}}}
	if checkElsewhere(rec, nil, false) == nil || checkElsewhere(rec, []string{"domain=example.com"}, false) != nil {
		t.Error("a required setting is accepted once it is named")
	}
	rec.Settings = append(rec.Settings, recipe.Setting{Key: "token", Kind: tui.FieldMasked, Required: true})
	if checkElsewhere(rec, []string{"domain=example.com"}, false) == nil {
		t.Error("a recipe that needs a secret is refused")
	}
}
