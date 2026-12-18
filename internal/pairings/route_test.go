package pairings

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// wayName names a host by its ways, as the control station does.
func wayName(p Pairing) string {
	if p.Address == "" {
		return p.Relay.Machine + " (" + p.Relay.Person + ")"
	}
	return p.Address
}

func relayOf(machine string) *Relay { return &Relay{Service: "ssh", Person: "Ada", Machine: machine} }

func TestPairingsOfFormat3StayDirectAndAreWrittenWithAChangeOnly(t *testing.T) {
	dir := t.TempDir()
	doc := `{"schema":3,"pairings":[{"address":"a","port":22,"host_key_type":"t","host_key_fingerprint":"f","id":"x","role":"read",` +
		`"paired_at":"2030-01-02T03:04:05Z","key_fingerprint":"SHA256:k","group":"Family"}]}`
	ok(t, os.WriteFile(filepath.Join(dir, File), []byte(doc), 0o600))
	s := Open(Folder(dir))
	list, err := s.List()
	ok(t, err)
	if len(list) != 1 || list[0].Relay != nil || list[0].Address != "a" || list[0].Port != 22 || list[0].Group != "Family" {
		t.Fatalf("list = %+v", list)
	}
	if readFile(t, dir, File) != doc {
		t.Fatal("a file of format 3 was written by a read")
	}
	_, err = s.SetRoute("a", RouteChange{Relay: relayOf("tower")}, wayName)
	ok(t, err)
	if got := readFile(t, dir, File); !strings.Contains(got, `"schema": 4`) || !strings.Contains(got, `"machine": "tower"`) || !strings.Contains(got, `"group": "Family"`) {
		t.Fatalf("file = %s", got)
	}
}

func TestAFileWithAWayItsFormatDoesNotAllowIsRefused(t *testing.T) {
	entry := func(schema, ways string) string {
		return `{"schema":` + schema + `,"pairings":[{` + ways + `"host_key_type":"t","host_key_fingerprint":"f","id":"x","role":"read",` +
			`"paired_at":"2030-01-02T03:04:05Z","key_fingerprint":"SHA256:k"}]}`
	}
	const relay = `"relay":{"service":"ssh","person":"Ada","machine":"tower"},`
	for name, c := range map[string]struct {
		doc string
		ok  bool
	}{
		"relay only":                  {entry("4", relay), true},
		"both":                        {entry("4", `"address":"a","port":22,`+relay), true},
		"relay before format 4":       {entry("3", `"address":"a","port":22,`+relay), false},
		"no way":                      {entry("4", ""), false},
		"an address without a port":   {entry("4", `"address":"a",`+relay), false},
		"a name that is an option":    {entry("4", strings.Replace(relay, "tower", "--mode", 1)), false},
		"a name of a control":         {entry("4", strings.Replace(relay, "tower", `a\u001bb`, 1)), false},
		"a way without a person":      {entry("4", strings.Replace(relay, "Ada", "", 1)), false},
		"a field that nobody defined": {entry("4", strings.Replace(relay, `"service"`, `"host":"x","service"`, 1)), false},
	} {
		dir := t.TempDir()
		ok(t, os.WriteFile(filepath.Join(dir, File), []byte(c.doc), 0o600))
		if _, err := Open(Folder(dir)).List(); (err == nil) != c.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestHostsWithoutAnAddressAreToldApartByTheirKeyAndTheirWay(t *testing.T) {
	s, _ := openWith(t)
	add := func(fp string, p Pairing) { t.Helper(); p.HostKeyFingerprint = fp; ok(t, s.Add(p)) }
	add("one", Pairing{Relay: relayOf("tower"), ID: "office"})
	add("two", Pairing{Relay: relayOf("cellar"), ID: "office"})
	ok(t, s.SetKey(Pairing{HostKeyFingerprint: "two", ID: "office"}, "SHA256:new", ""))
	list, err := s.List()
	ok(t, err)
	if len(list) != 2 || list[0].KeyFingerprint == "SHA256:new" || list[1].KeyFingerprint != "SHA256:new" {
		t.Fatalf("list = %+v", list)
	}
	// A machine that was set up again has a new host key and takes the place of the old one.
	add("three", Pairing{Relay: relayOf("tower"), ID: "office"})
	if list, err = s.List(); err != nil || len(list) != 2 || list[0].HostKeyFingerprint != "two" || list[1].HostKeyFingerprint != "three" {
		t.Fatalf("list = %+v, %v", list, err)
	}
}

func TestAHostPairedAgainKeepsItsWayOverQrelayUnlessItNamesAnother(t *testing.T) {
	s, _ := openWith(t)
	relay := func() Relay { t.Helper(); list, err := s.List(); ok(t, err); return *list[len(list)-1].Relay }
	ok(t, s.Add(Pairing{Relay: relayOf("tower"), HostKeyFingerprint: "one", ID: "a"}))
	ok(t, s.Add(Pairing{Address: "a", Port: 22, HostKeyFingerprint: "one", ID: "b"}))
	if relay() != *relayOf("tower") {
		t.Fatalf("relay = %+v", relay())
	}
	ok(t, s.Add(Pairing{Address: "a", Port: 22, Relay: relayOf("cellar"), HostKeyFingerprint: "one", ID: "c"}))
	if relay() != *relayOf("cellar") {
		t.Fatalf("relay = %+v", relay())
	}
	// Another host at the same address does not inherit the way.
	ok(t, s.Add(Pairing{Address: "a", Port: 22, HostKeyFingerprint: "two", ID: "d"}))
	if list, err := s.List(); err != nil || len(list) != 1 || list[0].Relay != nil {
		t.Fatalf("list = %+v, %v", list, err)
	}
}

func TestTheWaysToAHostAreSetAndCleared(t *testing.T) {
	s, dir := openWith(t, "a", "b")
	p, err := s.SetRoute("a", RouteChange{Relay: relayOf("tower"), RelayOnly: true}, wayName)
	if err != nil || p.Address != "" || p.Port != 0 || wayName(p) != "tower (Ada)" {
		t.Fatalf("relay only = %+v, %v", p, err)
	}
	before := readFile(t, dir, File)
	for name, c := range map[string]struct {
		host   string
		change RouteChange
		want   error
	}{
		"unknown host":        {"zzz", RouteChange{Relay: relayOf("x")}, ErrUnknownHost},
		"no way left":         {"b", RouteChange{RelayOnly: true}, ErrLastRoute},
		"the name of another": {"tower (Ada)", RouteChange{Address: "b", Port: 22}, ErrRouteTaken},
		"the way of another":  {"b", RouteChange{Relay: relayOf("tower"), RelayOnly: true}, ErrRouteTaken},
		"an option":           {"b", RouteChange{Relay: relayOf("--mode")}, ErrRoute},
		"no host name":        {"b", RouteChange{Address: "-oProxyCommand=x", Port: 22}, ErrRoute},
		"no port":             {"b", RouteChange{Address: "c"}, ErrRoute},
		"port out of range":   {"b", RouteChange{Address: "c", Port: 70000}, ErrRoute},
		"only and an address": {"b", RouteChange{Relay: relayOf("x"), RelayOnly: true, Address: "c", Port: 22}, ErrRoute},
	} {
		if _, err := s.SetRoute(c.host, c.change, wayName); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
	if _, err := s.ClearRelay("tower (Ada)", wayName); !errors.Is(err, ErrLastRoute) {
		t.Errorf("clear of the only way: %v", err)
	}
	if readFile(t, dir, File) != before {
		t.Fatal("a refused change wrote the file")
	}
	if p, err = s.SetRoute("tower (Ada)", RouteChange{Address: "c", Port: 2222}, wayName); err != nil || p.Address != "c" || p.Relay == nil {
		t.Fatalf("address = %+v, %v", p, err)
	}
	if p, err = s.ClearRelay("c", wayName); err != nil || p.Relay != nil || p.Port != 2222 {
		t.Fatalf("clear = %+v, %v", p, err)
	}
}
