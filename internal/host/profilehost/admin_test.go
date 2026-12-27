package profilehost

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
)

// newKey is an invented public key line and its fingerprint.
func newKey(t *testing.T) (string, string) {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	k, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSuffix(string(ssh.MarshalAuthorizedKey(k)), "\n") + " demo key", ssh.FingerprintSHA256(k)
}

func TestTheAdminIsAtLeastTheNamedOne(t *testing.T) {
	line, fp := newKey(t)
	_, other := newKey(t)
	open, locked := false, true
	user := func(name string, admin bool, lock *bool, keys ...string) hostadmin.User {
		u := hostadmin.User{Name: name, UID: 1000, Admin: admin, Locked: lock, SSHKeys: []hostadmin.SSHKey{}}
		for _, k := range keys {
			u.SSHKeys = append(u.SSHKeys, hostadmin.SSHKey{Fingerprint: k})
		}
		return u
	}
	unreadable := user("alice", true, &open)
	unreadable.SSHKeys = nil
	for name, tt := range map[string]struct {
		users   []hostadmin.User
		status  profile.Status
		actions []string
		message string
	}{
		"missing user":    {nil, profile.StatusDiffers, []string{hostchange.ActionUserCreate}, profile.AdminUserMissing + "alice"},
		"missing right":   {[]hostadmin.User{user("alice", false, &open, fp)}, profile.StatusDiffers, []string{hostchange.ActionUserSetAdmin}, profile.AdminRightMissing + "alice"},
		"missing key":     {[]hostadmin.User{user("alice", true, &open, other)}, profile.StatusDiffers, []string{hostchange.ActionUserAddKey}, profile.AdminKeyMissing + fp + " (demo key)"},
		"others are kept": {[]hostadmin.User{user("alice", true, &open, fp, other), user("bob", true, &open, other)}, profile.StatusFits, nil, "fits"},
		"locked":          {[]hostadmin.User{user("alice", false, &locked, fp)}, profile.StatusDiffers, nil, "no usable password"},
		"keys unreadable": {[]hostadmin.User{unreadable}, profile.StatusUnread, nil, "cannot be read"},
	} {
		e := profile.Env{Root: true, Admin: func(context.Context) (profile.AdminPlanner, error) { return adminPlanner(tt.users), nil }}
		eff, err := profile.Merge(map[profile.Layer][]byte{profile.LayerBase: []byte("format: 1\nadmin: {user: alice, keys: [\"" + line + "\"]}\n")})
		if err != nil {
			t.Fatal(err)
		}
		d := profile.CompareWanted(context.Background(), eff, e)[0]
		var actions []string
		for _, s := range d.Steps {
			actions = append(actions, s.Action)
			if slices.Contains(s.Args, "off") {
				t.Errorf("%s: a step takes something away: %v", name, s.Args)
			}
		}
		if d.Status != tt.status || !slices.Equal(actions, tt.actions) || !strings.Contains(d.Message, tt.message) {
			t.Errorf("%s: %s %v %q", name, d.Status, actions, d.Message)
		}
		if name == "missing user" {
			checkCreateStep(t, d.Steps[0])
		}
	}
}

func checkCreateStep(t *testing.T, s profile.Step) {
	t.Helper()
	in, err := Input(s, []byte("demo-password"))
	var got hostchange.CreateInput
	if err != nil || !s.Password || len(s.Keys) != 1 || json.Unmarshal(in, &got) != nil || got.Password != "demo-password" ||
		!slices.Equal(got.Keys, s.Keys) || !slices.Equal(s.Args, []string{"alice", hostchange.OptionAdmin}) {
		t.Errorf("step %+v, input %v", s, err)
	}
	if _, err := Input(s, nil); err == nil {
		t.Error("a user is created without a password")
	}
}
