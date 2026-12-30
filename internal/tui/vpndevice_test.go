package tui

import (
	"bytes"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/vpnhub"
)

var deviceDemoPrivate = base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{9}, 32))

// deviceConf is the configuration the step writes for the device phone, with the private key where one is given.
func deviceConf(t *testing.T, private, dns string) string {
	t.Helper()
	hub := demoHub
	hub.PublicKey = vpnDemoKey
	m := vpnhub.Member{Name: "phone", Address: "10.99.0.4", PublicKey: vpnDemoKey, Device: true, Internet: dns != ""}
	conf, err := vpnhub.DeviceConfig(hub, m, private, dns)
	if err != nil {
		t.Fatal(err)
	}
	return string(conf)
}

// deviceModel is the tab of a hub whose change prints report and, on standard error, conf after some other lines.
func deviceModel(t *testing.T, lang i18n.Lang, conf string) (*Model, *fakeRoot) {
	t.Helper()
	m, f := vpnModel(t, lang, hubRead(time.Now().Add(time.Hour)))
	standIn(t, m, hostchange.ActionVPNDeviceAdd, hostchange.ActionVPNMemberRemove)
	f.report, f.stderr = appliedReport(hostchange.ActionVPNDeviceAdd), "reload ok\n"+conf+"done\n"
	return m, f
}

func fillDevice(m *Model, name string) {
	send(m, seq(keys("D"), typed(name))...)
}

func TestVPNDeviceShowsTheConfigurationOnceAndForgetsTheKey(t *testing.T) {
	conf := deviceConf(t, deviceDemoPrivate, "")
	m, f := deviceModel(t, i18n.English, conf)
	fillDevice(m, "phone")
	send(m, keys("ctrl+s")...)
	if s := flat(m.render()); m.modal == nil || !strings.Contains(s, "Add the device phone") || !strings.Contains(s, "wg genkey") || strings.Contains(s, "forwards the internet") {
		t.Fatalf("no question:\n%s", s)
	}
	if len(f.reqs) != 0 {
		t.Fatal("ran before the answer")
	}
	send(m, "y")
	capture := assertCaptured(t, f, "vpn.device-add phone vpn")
	if s := flat(m.render()); !strings.Contains(s, "Configuration of the device phone") || !strings.Contains(s, "▀") || !strings.Contains(s, "Save as file") {
		t.Fatalf("no code first:\n%s", s)
	}
	assertDeviceText(t, m, capture)
	send(m, "n")
	if s := flat(m.render()); m.modal != nil || strings.Contains(s, deviceDemoPrivate) || strings.Contains(toldFailure(m), deviceDemoPrivate) {
		t.Fatalf("the key outlived the screen:\n%s", s)
	}
}

// assertCaptured checks the last request: its standard error goes to a buffer, not to the terminal.
func assertCaptured(t *testing.T, f *fakeRoot, args string) *bytes.Buffer {
	t.Helper()
	last := f.reqs[len(f.reqs)-1]
	capture, ok := last.Capture.(*bytes.Buffer)
	if !ok || last.Live || !strings.HasSuffix(strings.Join(last.Args, " "), args) || f.live.Len() != 0 {
		t.Fatalf("the standard error is not captured: %#v, terminal %q", last, f.live.String())
	}
	return capture
}

// assertDeviceText checks the lower part of the screen of a configuration, and that the buffer of the run is clean.
func assertDeviceText(t *testing.T, m *Model, capture *bytes.Buffer) {
	t.Helper()
	send(m, keys("pgdown")...)
	s := flat(m.render())
	for _, w := range []string{"[Interface]", "PrivateKey = " + deviceDemoPrivate, "only time Qatlas Host shows the private key"} {
		if !strings.Contains(s, w) {
			t.Fatalf("the screen lacks %q:\n%s", w, s)
		}
	}
	if strings.Contains(s, "reload ok") || strings.Contains(s, "Done") {
		t.Errorf("shows other output:\n%s", s)
	}
	if bytes.Contains(capture.Bytes(), []byte(deviceDemoPrivate)) {
		t.Error("the buffer of the run still holds the key")
	}
}

func TestVPNDeviceWithAnOwnKeyShowsNoPrivateKey(t *testing.T) {
	m, f := deviceModel(t, i18n.German, deviceConf(t, "", ""))
	send(m, seq(keys("D"), typed("phone"), keys("tab", "pick:next", "tab"), typed(vpnDemoKey), keys("ctrl+s"))...)
	if s := flat(m.render()); m.modal == nil || !strings.Contains(s, "mit dem eingefügten öffentlichen Schlüssel") {
		t.Fatalf("no question:\n%s", s)
	}
	send(m, "y")
	if last := f.reqs[len(f.reqs)-1]; !strings.HasSuffix(strings.Join(last.Args, " "), "vpn.device-add phone vpn "+vpnDemoKey) {
		t.Fatalf("args %v", last.Args)
	}
	s := flat(m.render())
	if !strings.Contains(s, "Konfiguration des Geräts phone") || strings.Contains(s, "▀") || strings.Contains(s, "PrivateKey =") || strings.Contains(s, "einziges Mal") {
		t.Fatalf("own key screen:\n%s", s)
	}
}

func TestVPNDeviceChecksTheInputAtTheFields(t *testing.T) {
	for name, tc := range map[string]struct {
		keys []string
		typ  string
		want string
	}{
		"name":     {nil, "Phone 1", "not a name for a member"},
		"no key":   {[]string{"tab", "pick:next", "tab"}, "not-a-key", "not a public WireGuard key"},
		"key sent": {[]string{"tab", "tab"}, vpnDemoKey, "belongs to the choice that the app made the key"},
		"dns":      {[]string{"tab", "tab", "tab", "pick:next", "tab"}, "dns.example", "not the IP address of a DNS server"},
		"no dns":   {[]string{"tab", "tab", "tab", "pick:next"}, "", "needs the IP address of a DNS server"},
		"dns only": {[]string{"tab", "tab", "tab", "tab"}, "9.9.9.9", "belongs to the choice with the internet only"},
	} {
		m, f := deviceModel(t, i18n.English, "")
		first := "phone"
		if name == "name" {
			first = tc.typ
		}
		send(m, seq(keys("D"), typed(first), keys(tc.keys...), typed(tc.typ), keys("ctrl+s"))...)
		if name == "name" {
			send(m, keys()...)
		}
		if s := flat(m.render()); m.modal != nil || len(f.reqs) != 0 || !strings.Contains(s, tc.want) {
			t.Errorf("%s: not refused at its field (%q):\n%s", name, tc.want, s)
		}
	}
}

func TestVPNDeviceWithInternetSaysThatTheHubForwards(t *testing.T) {
	m, f := deviceModel(t, i18n.English, deviceConf(t, deviceDemoPrivate, "9.9.9.9"))
	send(m, seq(keys("D"), typed("phone"), keys("tab", "tab", "tab", "pick:next", "tab"), typed("9.9.9.9"), keys("ctrl+s"))...)
	if s := flat(m.render()); m.modal == nil || !strings.Contains(s, "forwards the internet traffic of the device") {
		t.Fatalf("no note on the internet:\n%s", s)
	}
	send(m, "y")
	if last := f.reqs[len(f.reqs)-1]; !strings.HasSuffix(strings.Join(last.Args, " "), "vpn.device-add phone internet 9.9.9.9") {
		t.Fatalf("args %v", last.Args)
	}
}

func TestVPNDeviceFileKeepsTheRulesOfTheCommandLine(t *testing.T) {
	conf := deviceConf(t, deviceDemoPrivate, "")
	m, _ := deviceModel(t, i18n.English, conf)
	fillDevice(m, "phone")
	send(m, seq(keys("ctrl+s"), keys("y"), keys("y"))...)
	dir := t.TempDir()
	taken := filepath.Join(dir, "taken.conf")
	if err := os.WriteFile(taken, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	send(m, seq(typed(taken), keys("enter"))...)
	if s := shown(m); !strings.Contains(s, "exists already") || !strings.Contains(s, "Give another path") {
		t.Fatalf("an existing file was not refused:\n%s", s)
	}
	if b, _ := os.ReadFile(taken); string(b) != "x" {
		t.Fatal("wrote over a file")
	}
	send(m, keys("esc", "pgdown")...)
	if s := shown(m); !strings.Contains(s, "PrivateKey = "+deviceDemoPrivate) {
		t.Fatalf("backing out lost the configuration:\n%s", s)
	}
	path := filepath.Join(dir, "phone.conf")
	send(m, seq(keys("y"), typed(path), keys("enter"))...)
	got, err := os.ReadFile(path)
	fi, _ := os.Stat(path)
	if err != nil || string(got) != conf || fi.Mode().Perm() != 0o600 {
		t.Fatalf("file: %v %q %v", err, got, fi)
	}
	send(m, keys("pgdown")...)
	if s := shown(m); !strings.Contains(s, "Saved to "+path) {
		t.Fatalf("no note on the file:\n%s", s)
	}
	send(m, "n")
	if m.modal != nil || strings.Contains(shown(m), deviceDemoPrivate) {
		t.Fatal("the key outlived the screen")
	}
}

func TestVPNDeviceIsListedAsADeviceAndRemovedLikeAMember(t *testing.T) {
	r := hubRead(time.Now().Add(time.Hour))
	r.members = append(r.members, vpnhub.Member{Name: "phone", Address: "10.99.0.4", PublicKey: vpnDemoKey, Device: true, Internet: true,
		Joined: time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)})
	m, f := vpnModel(t, i18n.English, r)
	standIn(t, m, hostchange.ActionVPNMemberRemove)
	if s := flat(m.render()); !strings.Contains(s, "phone 10.99.0.4 device (the VPN and the internet)") || !strings.Contains(s, "Add device") {
		t.Fatalf("the device is not marked:\n%s", s)
	}
	send(m, seq(keys("x"), keys("pick:next"), keys("ctrl+s"))...)
	if s := flat(m.render()); m.modal == nil || !strings.Contains(s, "Remove the device phone from the VPN") {
		t.Fatalf("no question:\n%s", s)
	}
	send(m, "y")
	if !askedApply(f, hostchange.ActionVPNMemberRemove) {
		t.Fatalf("requests: %v", f.reqs)
	}
}
