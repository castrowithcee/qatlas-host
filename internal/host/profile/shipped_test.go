package profile

import (
	"strings"
	"testing"
)

func TestEveryShippedProfileFitsInBothLanguages(t *testing.T) {
	for _, s := range ShippedProfiles() {
		for _, lang := range Languages {
			data, err := ShippedText(s.Name, lang)
			if err != nil {
				t.Fatal(err)
			}
			if err := Validate(s.Layer, data); err != nil {
				t.Errorf("%s (%s): %v", s.Name, lang, err)
			}
			rep, err := Check(data, Options{KnownRecipes: true})
			if err != nil || !rep.Fits() {
				t.Errorf("%s (%s): %v %+v", s.Name, lang, err, rep)
			}
			if _, _, err := Parse(data, Options{}); err != nil {
				t.Error(err)
			}
		}
		if s.Description["en"] == "" || s.Description["de"] == "" {
			t.Errorf("%s has no description in both languages", s.Name)
		}
	}
}

func TestShippedProfilesHoldNoAdminOrPassword(t *testing.T) {
	for _, s := range ShippedProfiles() {
		data, _ := ShippedText(s.Name, "en")
		_, v, err := Parse(data, Options{})
		if err != nil || v.Admin != nil {
			t.Errorf("%s: admin %v, err %v", s.Name, v.Admin, err)
		}
	}
}

func TestShippedSetupMergesBaseAndRole(t *testing.T) {
	data, err := ShippedSetup("secure-base", "web-host-caddy")
	if err != nil {
		t.Fatal(err)
	}
	_, v, err := Parse(data, Options{Setup: true, KnownRecipes: true})
	if err != nil {
		t.Fatal(err)
	}
	if v.SSH == nil || !v.SSH.Harden || v.SSH.Port != 0 || v.SSH.Random {
		t.Errorf("ssh = %+v", v.SSH)
	}
	if v.Updates == nil || !v.Updates.Automatic {
		t.Errorf("updates = %+v", v.Updates)
	}
	// The role replaces recipes and firewall as a whole, so it must name fail2ban and SSH itself.
	if strings.Join(v.Recipes, ",") != "docker,caddy,fail2ban" {
		t.Errorf("recipes = %v", v.Recipes)
	}
	if v.Firewall == nil || len(v.Firewall.Ports) != 3 || v.Firewall.Ports[0].Port != 22 || v.Firewall.Ports[2].Port != 443 {
		t.Errorf("firewall = %+v", v.Firewall)
	}
	if v.Admin != nil {
		t.Error("admin must be absent")
	}
}

func TestShippedSetupBaseAlone(t *testing.T) {
	data, err := ShippedSetup("secure-base", "")
	if err != nil {
		t.Fatal(err)
	}
	_, v, err := Parse(data, Options{Setup: true, KnownRecipes: true})
	if err != nil || v.Firewall == nil || len(v.Firewall.Ports) != 0 || len(v.Recipes) != 1 {
		t.Errorf("%+v %v", v, err)
	}
}

func TestShippedSetupRefusesWrongLayer(t *testing.T) {
	if _, err := ShippedSetup("web-host-caddy", ""); err == nil {
		t.Error("a role is no base")
	}
	if _, err := ShippedSetup("secure-base", "nope"); err == nil {
		t.Error("unknown role")
	}
}

func TestEmptyPortListFitsButMissingOrEmptyValueDoesNot(t *testing.T) {
	for doc, fits := range map[string]bool{
		"format: 1\nfirewall:\n  ports: []\n": true,
		"format: 1\nfirewall:\n  ports:\n":    false,
		"format: 1\nfirewall:\n  {}\n":        false,
		"format: 1\nfirewall:\n  ports: ~\n":  false,
	} {
		rep, err := Check([]byte(doc), Options{})
		if err != nil || rep.Fits() != fits {
			t.Errorf("%q: fits %v, err %v", doc, rep.Fits(), err)
		}
	}
	_, v, _ := Parse([]byte("format: 1\nfirewall:\n  ports: []\n"), Options{})
	if v.Firewall == nil || len(v.Firewall.Ports) != 0 {
		t.Errorf("firewall = %+v", v.Firewall)
	}
	eff, err := Merge(map[Layer][]byte{LayerBase: []byte("format: 1\nfirewall:\n  ports: []\n")})
	if err != nil || len(eff.Blocks) != 1 {
		t.Errorf("%v %+v", err, eff)
	}
}
