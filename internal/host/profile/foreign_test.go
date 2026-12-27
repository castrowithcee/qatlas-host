package profile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAProfileForAnotherHostIsCheckedBeforeItLeaves(t *testing.T) {
	const marker = "zz-marker"
	for name, tc := range map[string]struct{ layer, text, want string }{
		"fits":              {"role", "format: 1\nupdates:\n  automatic: true\n", ""},
		"unknown recipe":    {"role", "format: 1\nrecipes: [a-newer-recipe]\n", ""},
		"no layer":          {marker, "format: 1\n", "layer"},
		"password":          {"base", "format: 1\nadmin:\n  user: demo\n  password: " + marker + "\n", "password"},
		"control character": {"role", "format: 1\n#\x1b[2J\n", "control character"},
		"no UTF-8":          {"role", "format: 1\n#\xff\n", "control character"},
		"newer format":      {"role", "format: 9\n", "newer"},
		"no profile":        {"role", marker + ": [", "YAML"},
		"too large":         {"role", "format: 1\n#" + strings.Repeat("x", MaxBytes), "larger"},
		"wrong field":       {"role", "format: 1\nupdates:\n  automatic: " + marker + "\n", "updates"},
	} {
		format, err := CheckOutgoing(tc.layer, tc.text)
		if tc.want == "" {
			if err != nil || format != 1 {
				t.Errorf("%s: format %d, %v", name, format, err)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), marker) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := CheckForeign(LayerRole, "format: 1\nrecipes: [a-newer-recipe]\n"); err == nil {
		t.Error("the host that gets it took an unknown recipe")
	}
}

func TestAShippedProfileForAnotherHostDoesNotNameItself(t *testing.T) {
	for _, s := range ShippedProfiles() {
		for _, lang := range Languages {
			text, err := ShippedOffer(s.Name, lang)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := CheckOutgoing(string(s.Layer), string(text)); err != nil {
				t.Errorf("%s: %v", s.Name, err)
			}
			for _, other := range ShippedProfiles() {
				if strings.Contains(string(text), other.Name) {
					t.Errorf("%s (%s) names %s", s.Name, lang, other.Name)
				}
			}
		}
	}
	if _, err := ShippedOffer("no-such", "en"); err == nil {
		t.Error("an unknown name was taken")
	}
}

func TestOnlyARegularFileIsReadAsAProfile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "web.yaml")
	if err := os.WriteFile(path, []byte(strings.Repeat("x", MaxBytes+10)), 0o600); err != nil {
		t.Fatal(err)
	}
	if data, err := ReadTextFile(path); err != nil || len(data) != MaxBytes+1 {
		t.Fatalf("%d bytes, %v", len(data), err)
	}
	for _, bad := range []string{dir, filepath.Join(dir, "none.yaml")} {
		if _, err := ReadTextFile(bad); err == nil {
			t.Errorf("%s was read", bad)
		}
	}
}
