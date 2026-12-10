package hostchange

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/vpnhub"
)

// useInviteClock fixes the clock of the invitations at at.
func useInviteClock(t *testing.T, at time.Time) {
	t.Helper()
	old := inviteNow
	inviteNow = func() time.Time { return at }
	t.Cleanup(func() { inviteNow = old })
}

// hubWithInvitation sets a hub up and invites the host "web-1"; it returns the hub and its invitation.
func hubWithInvitation(t *testing.T) (*vpnWorld, *Runner, vpnhub.Invitation) {
	t.Helper()
	useInviteClock(t, inviteNowFixed)
	w, r := newVPNFixture(t)
	if _, err := r.Apply(t.Context(), ActionVPNHubSetup, setupArgs, nil); err != nil {
		t.Fatal(err)
	}
	res, err := r.Apply(t.Context(), ActionVPNMemberInvite, []string{"web-1"}, nil)
	if err != nil || res.Entry.Result != ResultApplied || !res.Entry.Reversible {
		t.Fatalf("invite: %v %+v", err, res.Entry)
	}
	st, _ := vpnhub.Read(w.fw.path(vpnhub.StatePath))
	inv, ok := st.Invitation("web-1")
	if !ok {
		t.Fatalf("no invitation in %+v", st)
	}
	return w, r, inv
}

// joined lets an invented second host join with the invitation and returns it with its answer. The paths of the
// built-in steps point at the second host until the test ends or at returns to the hub.
func joined(t *testing.T, inv vpnhub.Invitation) (*vpnWorld, *Runner, vpnhub.Answer, Entry) {
	t.Helper()
	m, r := newVPNFixture(t)
	res, err := r.Apply(t.Context(), ActionVPNJoin, []string{inv.String()}, nil)
	if err != nil || res.Entry.Result != ResultApplied || !res.Entry.Reversible {
		t.Fatalf("join: %v %+v", err, res.Entry)
	}
	st, err := vpnhub.Read(m.fw.path(vpnhub.StatePath))
	if err != nil || st.Membership == nil {
		t.Fatalf("membership %+v %v", st, err)
	}
	return m, r, st.Membership.Answer(), res.Entry
}

func (w *vpnWorld) at() { vpnRoot = w.fw.root }

func TestVPNMemberJoinsTheHub(t *testing.T) {
	hub, hr, inv := hubWithInvitation(t)
	if inv.Address.String() != "10.99.0.2/24" || inv.Endpoint() != "vpn.example.org:51820" || inv.Expires != inviteNowFixed.Add(24*time.Hour) {
		t.Errorf("invitation %+v", inv)
	}
	hubKey, _ := vpnhub.PublicKey(hub.keys[0])
	if inv.HubKey != hubKey {
		t.Errorf("the invitation names the key %s, not the public key of the hub", inv.HubKey)
	}
	member, _, ans, _ := joined(t, inv)
	checkMember(t, member, hubKey, inv, ans)
	hub.at()
	res, err := hr.Apply(t.Context(), ActionVPNMemberAdd, []string{ans.String()}, nil)
	if err != nil || res.Entry.Result != ResultApplied || res.Entry.Check != CheckPassed {
		t.Fatalf("add: %v %+v", err, res.Entry)
	}
	checkHubHasMember(t, hub, ans)
	assertNoPrivateKeys(t, hub, member)
}

func checkMember(t *testing.T, member *vpnWorld, hubKey string, inv vpnhub.Invitation, ans vpnhub.Answer) {
	t.Helper()
	conf := member.read(t, vpnhub.ConfigPath)
	for _, want := range []string{"Address = 10.99.0.2/24", "PrivateKey = " + member.keys[0], "PublicKey = " + hubKey,
		"Endpoint = vpn.example.org:51820", "AllowedIPs = 10.99.0.0/24"} {
		if !strings.Contains(conf, want) {
			t.Errorf("member config lacks %q:\n%s", want, conf)
		}
	}
	if own, _ := vpnhub.PublicKey(member.keys[0]); ans.Key != own || ans.ID != inv.ID || !member.active {
		t.Errorf("answer %+v, own key %s, active %v", ans, own, member.active)
	}
}

func checkHubHasMember(t *testing.T, hub *vpnWorld, ans vpnhub.Answer) {
	t.Helper()
	if !strings.Contains(hub.read(t, vpnhub.ConfigPath), "PublicKey = "+ans.Key+"\nAllowedIPs = 10.99.0.2/32\n") || hub.peers[ans.Key] != "10.99.0.2/32" {
		t.Errorf("peer missing: %v\n%s", hub.peers, hub.read(t, vpnhub.ConfigPath))
	}
	st, _ := vpnhub.Read(hub.fw.path(vpnhub.StatePath))
	if len(st.Invites) != 0 || len(st.Members) != 1 || st.Members[0].Name != "web-1" || st.Members[0].PublicKey != ans.Key {
		t.Errorf("state %+v", st)
	}
}

// assertNoPrivateKeys looks through every file of the invented hosts, their journals included, and every command
// that ran: a private key may only be in the configuration of its own interface.
func assertNoPrivateKeys(t *testing.T, worlds ...*vpnWorld) {
	t.Helper()
	var keys []string
	var calls []string
	for _, w := range worlds {
		keys = append(keys, w.keys...)
		calls = append(calls, w.calls...)
	}
	for _, w := range worlds {
		conf := w.fw.path(vpnhub.ConfigPath)
		_ = filepath.WalkDir(filepath.Dir(w.fw.root), func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || p == conf {
				return err
			}
			b, _ := os.ReadFile(p)
			for _, k := range keys {
				if strings.Contains(string(b), k) {
					t.Errorf("a private key is in %s", p)
				}
			}
			return nil
		})
	}
	for _, k := range keys {
		if strings.Contains(strings.Join(calls, "\n"), k) {
			t.Error("a private key is in a command")
		}
	}
}

func TestVPNMemberAnswerIsUsedOnce(t *testing.T) {
	hub, hr, inv := hubWithInvitation(t)
	_, _, ans, _ := joined(t, inv)
	hub.at()
	if _, err := hr.Apply(t.Context(), ActionVPNMemberAdd, []string{ans.String()}, nil); err != nil {
		t.Fatal(err)
	}
	before := hub.read(t, vpnhub.ConfigPath)
	if _, err := hr.Apply(t.Context(), ActionVPNMemberAdd, []string{ans.String()}, nil); err == nil || !strings.Contains(err.Error(), "no open invitation") {
		t.Fatalf("second answer: %v", err)
	}
	if hub.read(t, vpnhub.ConfigPath) != before {
		t.Error("the configuration changed")
	}
}

func TestVPNMemberExpiredInvitationIsRefused(t *testing.T) {
	hub, hr, inv := hubWithInvitation(t)
	_, _, ans, _ := joined(t, inv)
	useInviteClock(t, inv.Expires)
	hub.at()
	if _, err := hr.Apply(t.Context(), ActionVPNMemberAdd, []string{ans.String()}, nil); err == nil || !strings.Contains(err.Error(), "expired") {
		t.Fatalf("expired answer: %v", err)
	}
	m, mr := newVPNFixture(t)
	if _, err := mr.Apply(t.Context(), ActionVPNJoin, []string{inv.String()}, nil); err == nil || !strings.Contains(err.Error(), "expired") {
		t.Fatalf("expired invitation: %v", err)
	}
	if m.exists(vpnhub.ConfigPath) || m.exists(vpnhub.StatePath) || len(m.calls) != 0 {
		t.Errorf("the host changed: %v", m.calls)
	}
}

func TestVPNMemberAddAndRemoveAreUndone(t *testing.T) {
	hub, hr, inv := hubWithInvitation(t)
	_, _, ans, _ := joined(t, inv)
	hub.at()
	conf, state := hub.read(t, vpnhub.ConfigPath), hub.read(t, vpnhub.StatePath)
	added, err := hr.Apply(t.Context(), ActionVPNMemberAdd, []string{ans.String()}, nil)
	if err != nil {
		t.Fatal(err)
	}
	removed, err := hr.Apply(t.Context(), ActionVPNMemberRemove, []string{"web-1"}, nil)
	if err != nil || removed.Entry.Result != ResultApplied || len(hub.peers) != 0 || strings.Contains(hub.read(t, vpnhub.ConfigPath), ans.Key) {
		t.Fatalf("remove: %v %+v peers %v", err, removed.Entry, hub.peers)
	}
	if u, err := hr.Undo(t.Context(), removed.Entry.ID); err != nil || u.Entry.Result != ResultApplied || hub.peers[ans.Key] == "" {
		t.Fatalf("undo of the removal: %v %+v", err, u.Entry)
	}
	if u, err := hr.Undo(t.Context(), added.Entry.ID); err != nil || u.Entry.Result != ResultApplied {
		t.Fatalf("undo of the add: %v %+v", err, u.Entry)
	}
	if hub.read(t, vpnhub.ConfigPath) != conf || hub.read(t, vpnhub.StatePath) != state || len(hub.peers) != 0 {
		t.Errorf("the hub is not back:\n%s\n%s", hub.read(t, vpnhub.ConfigPath), hub.read(t, vpnhub.StatePath))
	}
}

func TestVPNMemberRemoveTakesBackAnInvitation(t *testing.T) {
	hub, hr, inv := hubWithInvitation(t)
	if _, err := hr.Apply(t.Context(), ActionVPNMemberRemove, []string{"web-1"}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := hr.Apply(t.Context(), ActionVPNMemberAdd, []string{vpnhub.Answer{ID: inv.ID, Key: inv.HubKey}.String()}, nil); err == nil {
		t.Error("an answer to a removed invitation was taken")
	}
	if _, err := hr.Apply(t.Context(), ActionVPNMemberRemove, []string{"web-1"}, nil); err == nil || !strings.Contains(err.Error(), "neither") {
		t.Errorf("second removal: %v", err)
	}
	_ = hub
}

func TestVPNMemberInviteRefusals(t *testing.T) {
	_, r := newVPNFixture(t)
	if _, err := r.Apply(t.Context(), ActionVPNMemberInvite, []string{"web-1"}, nil); err == nil || !strings.Contains(err.Error(), "not the hub") {
		t.Errorf("invite without a hub: %v", err)
	}
	_, hr, _ := hubWithInvitation(t)
	for _, args := range [][]string{{"web-1"}, {"Web 1"}, {"a\nb"}, {}} {
		if _, err := hr.Apply(t.Context(), ActionVPNMemberInvite, args, nil); err == nil {
			t.Errorf("accepted %q", args)
		}
	}
	if _, err := hr.Apply(t.Context(), ActionVPNMemberInvite, []string{"web-2"}, nil); err != nil {
		t.Fatal(err)
	}
}

func TestVPNJoinUndoAndRefusals(t *testing.T) {
	_, _, inv := hubWithInvitation(t)
	m, r, _, entry := joined(t, inv)
	if _, err := r.Apply(t.Context(), ActionVPNJoin, []string{inv.String()}, nil); err == nil || !strings.Contains(err.Error(), "member of the hub") {
		t.Errorf("second join: %v", err)
	}
	if u, err := r.Undo(t.Context(), entry.ID); err != nil || u.Entry.Result != ResultApplied {
		t.Fatalf("undo: %v %+v", err, u.Entry)
	}
	if m.exists(vpnhub.ConfigPath) || m.exists(vpnhub.StatePath) || m.active || m.enabled {
		t.Error("the join is not taken back")
	}
	for _, bad := range []string{"", "qhost-vpn-answer-v1:0123456789abcdef:" + inv.HubKey, inv.String() + "\n[Peer]", inv.String() + ":x"} {
		if _, err := r.Apply(t.Context(), ActionVPNJoin, []string{bad}, nil); err == nil {
			t.Errorf("joined with %q", bad)
		}
	}
}

func TestVPNMemberStepRefusesWrongArguments(t *testing.T) {
	key := strings.Repeat("A", 43) + "="
	for _, argv := range [][]string{
		{stepVPNMember}, {stepVPNMember, "invite", "Bad Name"}, {stepVPNMember, "accept", "xyz", key},
		{stepVPNMember, "peer-add", "web-1", "10.99.0.2", key + "\nEndpoint = x"}, {stepVPNMember, "peer-add", "web-1", "10.99.0.2/32", key},
		{stepVPNMember, "peer-remove", "nokey"}, {stepVPNMember, "join-config", "qhost-vpn-invitation-v1:x"}, {stepVPNMember, "drop", "../x"},
	} {
		if err := runVPNMemberStep(Command{Argv: argv, Builtin: true}); err == nil || !strings.Contains(err.Error(), "wrong arguments") {
			t.Errorf("accepted %q: %v", argv, err)
		}
	}
}
