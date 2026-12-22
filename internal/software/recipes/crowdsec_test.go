package recipes

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

var bookworm = map[string]string{recipe.HostDistro: "debian", recipe.HostCodename: "bookworm"}

func crowdsecFiles(t *testing.T, settings map[string]string) map[string]string {
	t.Helper()
	rec, _ := Default().Get(CrowdSecRecipeName)
	values, err := rec.Check(settings)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range bookworm {
		values[k] = v
	}
	files, err := rec.Files("apt", values)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, f := range files {
		out[f.Path] = string(f.Content)
	}
	return out
}

func TestCrowdSecRecipeIsRegistered(t *testing.T) {
	rec, ok := Default().Get(CrowdSecRecipeName)
	if !ok {
		t.Fatal("the recipe CrowdSec is not registered")
	}
	if !slices.Equal(rec.Packages(), []string{"crowdsec", "crowdsec-firewall-bouncer-nftables"}) ||
		!slices.Equal(rec.Units(), []string{"crowdsec.service", "crowdsec-firewall-bouncer.service"}) {
		t.Fatalf("%v %v", rec.Packages(), rec.Units())
	}
	var kinds []string
	for _, s := range rec.Steps {
		switch s.(type) {
		case recipe.Service, recipe.CrowdSecCollections, recipe.CrowdSecReader, recipe.Verify:
			kinds = append(kinds, fmt.Sprintf("%T", s))
		}
	}
	if !slices.Equal(kinds, []string{"recipe.Service", "recipe.Service", "recipe.CrowdSecCollections", "recipe.CrowdSecReader", "recipe.Verify"}) ||
		!slices.Equal(rec.MadeSecrets(), []string{recipe.CrowdSecReaderKey}) {
		t.Fatalf("steps %v, made secrets %v", kinds, rec.MadeSecrets())
	}
}

func TestCrowdSecThatIsThereIsForeign(t *testing.T) {
	rec := crowdsecRecipe()
	for name, have := range map[string]installed{
		"distribution package": {"crowdsec": "1.4.6-6"},
		"iptables bouncer":     {"crowdsec": "1.8.3", "crowdsec-firewall-bouncer-iptables": "0.0.34"},
		"bouncer alone":        {"crowdsec-firewall-bouncer-nftables": "0.0.34"},
		"debian bouncer alone": {"crowdsec-firewall-bouncer": "0.0.25"},
	} {
		if d, err := recipe.Detect(context.Background(), have, rec, recipe.NewState()); err != nil || d.Status != recipe.Foreign {
			t.Errorf("%s: %+v %v", name, d, err)
		}
	}
}

func TestCrowdSecSourceAndKeyArePinned(t *testing.T) {
	files := crowdsecFiles(t, nil)
	want := recipe.Head + "Types: deb\nURIs: https://packagecloud.io/crowdsec/crowdsec/debian\nSuites: bookworm\nComponents: main\n" +
		"Signed-By: /etc/apt/keyrings/qhost-crowdsec.asc\n"
	if got := files["/etc/apt/sources.list.d/qhost-crowdsec.sources"]; got != want {
		t.Errorf("%q", got)
	}
	sum := sha256.Sum256([]byte(files["/etc/apt/keyrings/qhost-crowdsec.asc"]))
	// The key of the package source of CrowdSec, fingerprint 6A89E3C2303A901A889971D3376ED5326E93CD0C.
	if got := hex.EncodeToString(sum[:]); got != "cd5729fe6f95d29efc48f1cfe63e0d4a3088506cf99f3cf74b572c4b70429980" {
		t.Errorf("the key changed: %s", got)
	}
}

func TestCrowdSecRPMSourceAndKeyArePinned(t *testing.T) {
	rec := crowdsecRecipe()
	values, err := rec.Check(nil)
	if err != nil {
		t.Fatal(err)
	}
	files, err := rec.Files("dnf", values)
	if err != nil || len(files) < 2 || files[0].Path != "/etc/yum.repos.d/qhost-crowdsec.repo" || files[1].Path != "/etc/pki/rpm-gpg/RPM-GPG-KEY-qhost-crowdsec" {
		t.Fatalf("%v %v", files, err)
	}
	want := recipe.Head + "[qhost-crowdsec]\nname=qhost crowdsec\nbaseurl=https://packagecloud.io/crowdsec/crowdsec/rpm_any/rpm_any/$basearch\nenabled=1\ngpgcheck=1\n" +
		"gpgkey=file:///etc/pki/rpm-gpg/RPM-GPG-KEY-qhost-crowdsec\n"
	if got := string(files[0].Content); got != want {
		t.Errorf("%q", got)
	}
	sum := sha256.Sum256(files[1].Content)
	// The key of the RPM packages of CrowdSec, fingerprint 9082D8CACBBEB0DAB218BAB04C3D386C3CDF0DB4.
	if got := hex.EncodeToString(sum[:]); got != "f660f2924c969b319864569f0ad5f9f97adc4bd75e28a5cbf9ea4cf2bf55c676" {
		t.Errorf("the key changed: %s", got)
	}
}

func TestCrowdSecWritesOnlyItsOverlaysWithOneAPIAddress(t *testing.T) {
	files := crowdsecFiles(t, map[string]string{"lapi-address": "[::1]:8081", "ignore": "192.0.2.10, 198.51.100.0/24 2001:db8::/32"})
	if len(files) != 7 {
		t.Fatalf("%d files: %v", len(files), files)
	}
	// The files the packages create hold the login of the local API and the key of the bouncer: never written.
	for _, secret := range []string{"/etc/crowdsec/local_api_credentials.yaml", "/etc/crowdsec/bouncers/crowdsec-firewall-bouncer.yaml",
		"/etc/crowdsec/config.yaml", "/etc/crowdsec/online_api_credentials.yaml"} {
		if _, ok := files[secret]; ok {
			t.Errorf("%s is written", secret)
		}
	}
	for path, line := range map[string]string{
		"/etc/crowdsec/config.yaml.local":                             "\napi:\n  server:\n    listen_uri: \"[::1]:8081\"\n",
		"/etc/crowdsec/local_api_credentials.yaml.local":              "\nurl: \"http://[::1]:8081/\"\n",
		"/etc/crowdsec/bouncers/crowdsec-firewall-bouncer.yaml.local": "\napi_url: \"http://[::1]:8081/\"\n",
	} {
		if !strings.HasSuffix(files[path], line) {
			t.Errorf("%s: %q", path, files[path])
		}
	}
	wl := files["/etc/crowdsec/parsers/s02-enrich/qhost-whitelist.yaml"]
	want := "  cidr:\n    - \"127.0.0.0/8\"\n    - \"::1/128\"\n    - \"192.0.2.10/32\"\n    - \"198.51.100.0/24\"\n    - \"2001:db8::/32\"\n"
	if !strings.Contains(wl, "\nname: qhost/whitelist\n") || !strings.HasSuffix(wl, want) {
		t.Errorf("%q", wl)
	}
}

func TestCrowdSecDefaultsKeepTheAPIOnLoopbackAndWhitelistThisHost(t *testing.T) {
	files := crowdsecFiles(t, nil)
	if !strings.HasSuffix(files["/etc/crowdsec/config.yaml.local"], "listen_uri: \"127.0.0.1:8080\"\n") ||
		!strings.HasSuffix(files["/etc/crowdsec/bouncers/crowdsec-firewall-bouncer.yaml.local"], "api_url: \"http://127.0.0.1:8080/\"\n") {
		t.Errorf("%v", files)
	}
	if !strings.HasSuffix(files["/etc/crowdsec/parsers/s02-enrich/qhost-whitelist.yaml"], "  cidr:\n    - \"127.0.0.0/8\"\n    - \"::1/128\"\n") {
		t.Errorf("%q", files["/etc/crowdsec/parsers/s02-enrich/qhost-whitelist.yaml"])
	}
}

func TestCrowdSecSettingsRefuseInjectionAndForeignAddresses(t *testing.T) {
	rec := crowdsecRecipe()
	for key, values := range map[string][]string{
		"lapi-address": {"0.0.0.0:8080", "192.0.2.1:8080", "[2001:db8::1]:8080", "[::]:8080", "localhost:8080", "127.0.0.1",
			"127.0.0.1:0", "127.0.0.1:65536", "127.0.0.1:08080", "[::1%lo]:8080", "[::ffff:127.0.0.1]:8080", "127.0.0.1:8080\nlisten_uri: 0.0.0.0:80",
			"127.0.0.1:8080\" ", "127.0.0.1:8080 # x", "{127.0.0.1:8080}", "http://127.0.0.1:8080"},
		"ignore":      {"example.org", "192.0.2.1\n- 0.0.0.0/0", "192.0.2.1\"]", "192.0.2.1: x", "- 0.0.0.0/0", "fe80::1%eth0", "*", "192.0.2.0/24 &anchor"},
		"collections": {"nginx", "ssh\n", "crowdsecurity/sshd"},
	} {
		for _, v := range values {
			if _, err := rec.Check(map[string]string{key: v}); err == nil {
				t.Errorf("%s=%q was accepted", key, v)
			}
		}
	}
	for _, v := range []string{"127.0.0.1:8080", "127.0.0.2:9090", "[::1]:8080"} {
		if _, err := rec.Check(map[string]string{"lapi-address": v}); err != nil {
			t.Errorf("%s: %v", v, err)
		}
	}
}
