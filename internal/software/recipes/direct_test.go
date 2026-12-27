package recipes

import (
	"maps"
	"regexp"
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// needsApproval are the recipes no control station runs without an approval, with the reason. A new recipe is added
// here, or to direct after a look at what it changes.
var needsApproval = map[string]string{
	DockerRecipeName:    "its engine writes rules of the firewall, and its group is worth root",
	"fail2ban":          "bans",
	"crowdsec":          "bans, and it makes a secret",
	"tailscale":         "VPN with a secret",
	"netbird":           "VPN with a secret",
	"wireguard":         "VPN",
	AideRecipeName:      "writes files on the host and switches off the schedule of its package",
	ArgusRecipeName:     "writes into the home of a user and runs the tests of any codebase there",
	"git":               "not opened to a station that acts without an approval",
	"make":              "not opened to a station that acts without an approval",
	TestRecipeName:      "has a secret",
	TestStackRecipeName: "has a secret",
}

func TestEveryRecipeIsDirectOrNamesItsReason(t *testing.T) {
	reg, err := NewRegistryWith("demo-package", "registry.example.test/demo/app:1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	known := map[string]bool{}
	for _, name := range reg.Names() {
		rec, _ := reg.Get(name)
		known[rec.Name] = true
		_, ok := Direct(rec.Name)
		if _, approval := needsApproval[rec.Name]; ok == approval {
			t.Errorf("%s: direct %v, listed as in need of an approval %v", rec.Name, ok, approval)
		}
		if !ok {
			continue
		}
		if len(rec.MadeSecrets()) > 0 || slices.ContainsFunc(rec.Settings, func(s recipe.Setting) bool { return s.Secret() }) {
			t.Errorf("%s runs without an approval and has a secret", rec.Name)
		}
		// Only what installs a package or a stack: no service of the host, no file outside a stack, no login anywhere.
		for _, s := range rec.Steps {
			switch s.(type) {
			case recipe.Package, recipe.EPEL, recipe.Stack:
			default:
				t.Errorf("%s runs without an approval and has the step %T", rec.Name, s)
			}
		}
	}
	for name := range maps.Keys(direct) {
		if !known[name] {
			t.Errorf("no recipe %s", name)
		}
	}
}

var published = regexp.MustCompile(`(?m)^\s*- "(\d+):\d+(/udp)?"`)

func TestTheDirectRecipesNameThePortsTheyPublish(t *testing.T) {
	for name, want := range direct {
		rec, _ := Default().Get(name)
		values, err := rec.Check(nil)
		if err != nil {
			t.Fatal(err)
		}
		files, err := rec.Files("apt", values)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, f := range files {
			for _, m := range published.FindAllStringSubmatch(string(f.Content), -1) {
				if m[2] == "" {
					m[2] = "/tcp"
				}
				got = append(got, m[1]+m[2])
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s publishes %v, names %v", name, got, want)
		}
	}
}

func TestCheckDirect(t *testing.T) {
	for _, c := range []struct {
		args      []string
		configure bool
		ok        bool
	}{
		{nil, false, false},
		{[]string{"tmux"}, false, true},
		{[]string{"tmux"}, true, true},
		{[]string{"tailscale"}, false, false},
		{[]string{"demo-none"}, false, false},
		{[]string{"traefik"}, false, true},
		{[]string{"traefik", "--enable-deploy"}, false, false},
		{[]string{"traefik"}, true, false},
		{[]string{"traefik", "acme-email="}, true, true},
		{[]string{"traefik", "acme-email=", "stack-labels=on"}, true, false},
		{[]string{"traefik", "stack-labels=off"}, false, true},
		{[]string{"traefik", "acme-email=", "--replace-changed=0"}, true, false},
	} {
		if err := CheckDirect(c.args, c.configure); (err == nil) != c.ok {
			t.Errorf("%q, configure %v: %v", c.args, c.configure, err)
		}
	}
}
