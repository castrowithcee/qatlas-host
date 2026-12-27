package station

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairclient/pairclienttest"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
	"github.com/castrowithcee/qatlas-host/internal/stationquery"
)

const (
	takesProfiles = `{"v":1,"ok":true,"result":{"proposals":[],"profile_format":1}}`
	keptProfile   = `{"v":1,"ok":true,"result":{"id":"h-0123456789abcdef","state":"open","action":"profile.receive","args":["role"],` +
		`"submitted":"2030-01-01T10:00:00Z","expires":"2030-01-15T10:00:00Z","profile":{"layer":"role"}}}`
)

// profileHost is a coupled host that answers the list of the proposals with list and a profile with kept.
type profileHost struct {
	name string
	*pairclienttest.Host
}

func newProfileHost(t *testing.T, files pairings.Folder, role, list, kept string) profileHost {
	t.Helper()
	key, err := pairings.LoadOrCreateKey(files)
	if err != nil {
		t.Fatal(err)
	}
	h := pairclienttest.Start(t, pairclienttest.Options{Invite: key.PublicKey(), Role: role, Answer: func(line string) []byte {
		if strings.Contains(line, `"`+control.StationProfileCommand+`"`) {
			return []byte(kept + "\n")
		}
		return []byte(list + "\n")
	}})
	p := pairings.Pairing{Address: h.Address, Port: h.Port, HostKeyType: h.KeyType, HostKeyFingerprint: h.Fingerprint, ID: "office", Role: role}
	if err := pairings.Open(files).Add(p); err != nil {
		t.Fatal(err)
	}
	return profileHost{stationquery.Name(p), h}
}

// sent returns the profiles the host read.
func (h profileHost) sent() (out []string) {
	for range len(h.Lines) {
		if line := <-h.Lines; strings.Contains(line, `"`+control.StationProfileCommand+`"`) {
			out = append(out, line)
		}
	}
	return out
}

func proposeTo(t *testing.T, files pairings.Folder, format int, confirm bool, hosts ...string) map[string]control.ProfileHost {
	t.Helper()
	res, err := moveStation(t, files).ProposeProfile(control.ProfileProposeArgs{Hosts: hosts, Layer: "role", Profile: "format: 1\n", Reason: "web hosts", Confirm: confirm}, format)
	if err != nil || len(res.Hosts) != len(hosts) || res.Format != format {
		t.Fatalf("propose = %+v, %v", res, err)
	}
	out := map[string]control.ProfileHost{}
	for _, h := range res.Hosts {
		out[h.Name] = h
	}
	return out
}

func TestEachHostHasItsOwnResultAndGetsTheProfileAtMostOnce(t *testing.T) {
	files := pairings.Folder(t.TempDir())
	refuse := func(code string) string {
		return `{"v":1,"ok":false,"error":{"code":"` + code + `","message":"no\u001b[2J"}}`
	}
	propose := control.StationRolePropose
	cases := map[string]struct {
		host             profileHost
		looked, answered string
		sent             int
	}{
		"kept":            {newProfileHost(t, files, propose, takesProfiles, keptProfile), control.ProfileHostReady, control.ProfileHostSubmitted, 1},
		"refused":         {newProfileHost(t, files, propose, takesProfiles, refuse(control.CodeInvalid)), control.ProfileHostReady, control.ProfileHostRefused, 1},
		"unclear":         {newProfileHost(t, files, propose, takesProfiles, "nonsense"), control.ProfileHostReady, control.ProfileHostUnclear, 1},
		"role read":       {newProfileHost(t, files, control.StationRoleRead, takesProfiles, keptProfile), control.ProfileHostReadOnly, control.ProfileHostReadOnly, 0},
		"no profiles":     {newProfileHost(t, files, propose, `{"v":1,"ok":true,"result":{"proposals":[]}}`, keptProfile), control.ProfileHostTooOld, control.ProfileHostTooOld, 0},
		"no proposals":    {newProfileHost(t, files, propose, refuse(control.CodeNotAllowed), keptProfile), control.ProfileHostTooOld, control.ProfileHostTooOld, 0},
		"no valid answer": {newProfileHost(t, files, propose, "nonsense", keptProfile), control.ProfileHostNotReached, control.ProfileHostNotReached, 0},
	}
	// Nothing listens on the port 1 of the loopback address.
	gone := pairings.Pairing{Address: "127.0.0.1", Port: 1, HostKeyType: "ssh-ed25519", HostKeyFingerprint: "SHA256:gone", ID: "office", Role: propose}
	if err := pairings.Open(files).Add(gone); err != nil {
		t.Fatal(err)
	}
	names := []string{stationquery.Name(gone)}
	for _, c := range cases {
		names = append(names, c.host.name)
	}
	looked := proposeTo(t, files, 1, false, names...)
	for name, c := range cases {
		if got := looked[c.host.name]; got.State != c.looked || got.ID != "" || len(c.host.sent()) != 0 {
			t.Errorf("a look at %s: %+v", name, got)
		}
	}
	answered := proposeTo(t, files, 1, true, names...)
	if got := answered[names[0]]; got.State != control.ProfileHostNotReached || got.Code != control.CodeCoupledUnreachable {
		t.Errorf("the host that is gone: %+v", got)
	}
	for name, c := range cases {
		wantProfileHost(t, name, answered[c.host.name], c.answered)
		lines := c.host.sent()
		if len(lines) != c.sent {
			t.Errorf("%s got the profile %d times", name, len(lines))
		}
		wantNothingElse(t, lines)
	}
}

func wantProfileHost(t *testing.T, name string, got control.ProfileHost, state string) {
	t.Helper()
	if got.State != state || (got.ID != "") != (state == control.ProfileHostSubmitted) || strings.Contains(got.Message, "\x1b") {
		t.Errorf("%s: %+v", name, got)
	}
	if state == control.ProfileHostTooOld && got.NeedsVersion != control.StationProfileSince {
		t.Errorf("%s names no release: %+v", name, got)
	}
}

// wantNothingElse checks that a host reads the layer, the text and the reason, and nothing else.
func wantNothingElse(t *testing.T, lines []string) {
	t.Helper()
	for _, line := range lines {
		var got struct {
			Args map[string]string
		}
		if err := json.Unmarshal([]byte(line), &got); err != nil || len(got.Args) != 3 || got.Args["layer"] != "role" || got.Args["profile"] != "format: 1\n" || got.Args["reason"] != "web hosts" {
			t.Errorf("a host read %s, %v", line, err)
		}
	}
}

func TestAProfileOfANewerFormatIsNotSentToAHostThatDoesNotReadIt(t *testing.T) {
	files := pairings.Folder(t.TempDir())
	older := newProfileHost(t, files, control.StationRolePropose, takesProfiles, keptProfile)
	newer := newProfileHost(t, files, control.StationRolePropose, strings.Replace(takesProfiles, `"profile_format":1`, `"profile_format":2`, 1), keptProfile)
	got := proposeTo(t, files, 2, true, older.name, newer.name)
	if h := got[older.name]; h.State != control.ProfileHostFormat || h.HostFormat != 1 || len(older.sent()) != 0 {
		t.Errorf("the older host: %+v", h)
	}
	if h := got[newer.name]; h.State != control.ProfileHostSubmitted {
		t.Errorf("the newer host: %+v", h)
	}
}

func TestAProfileGoesToAGroupAndToNobodyWhenAHostIsUnknown(t *testing.T) {
	files := pairings.Folder(t.TempDir())
	in := newProfileHost(t, files, control.StationRolePropose, takesProfiles, keptProfile)
	out := newProfileHost(t, files, control.StationRolePropose, takesProfiles, keptProfile)
	s := moveStation(t, files)
	if err := s.SetGroup(control.GroupSetArgs{Hosts: []string{in.name}, Group: "Family"}); err != nil {
		t.Fatal(err)
	}
	send := func(group *string, hosts ...string) (control.ProfileProposeResult, error) {
		return s.ProposeProfile(control.ProfileProposeArgs{Hosts: hosts, Group: group, Layer: "role", Profile: "format: 1\n", Confirm: true}, 1)
	}
	for code, call := range map[string]func() (control.ProfileProposeResult, error){
		control.CodeNotCoupled:  func() (control.ProfileProposeResult, error) { return send(nil, in.name, "192.0.2.1") },
		control.CodeNoSuchGroup: func() (control.ProfileProposeResult, error) { return send(new("Friends")) },
		control.CodeInvalid:     func() (control.ProfileProposeResult, error) { return send(nil) },
	} {
		var ce *control.Error
		if _, err := call(); !errors.As(err, &ce) || ce.Code != code {
			t.Errorf("%s: %v", code, err)
		}
	}
	res, err := send(new("Family"))
	if err != nil || len(res.Hosts) != 1 || res.Hosts[0].Group != "Family" || res.Hosts[0].State != control.ProfileHostSubmitted {
		t.Fatalf("group = %+v, %v", res, err)
	}
	if len(in.sent()) != 1 || len(out.sent()) != 0 {
		t.Error("the profile did not go to the hosts of the group only, once")
	}
}
