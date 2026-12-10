package hostservice

import (
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

func TestBanGroupsCountPerJailOrScenarioAndPerNetwork(t *testing.T) {
	bans := []control.SoftwareBan{
		{Tool: "fail2ban", Jail: "sshd", Address: "192.0.2.7"},
		{Tool: "fail2ban", Jail: "sshd", Address: "192.0.2.9"},
		{Tool: "fail2ban", Jail: "recidive", Address: "192.0.2.9"},
		{Tool: "fail2ban", Jail: "sshd", Address: "198.51.100.4"},
		{Tool: "fail2ban", Jail: "sshd", Address: "2001:db8:1::5"},
		{Tool: "fail2ban", Jail: "sshd", Address: "2001:db8:1:2::6"},
		{Tool: "crowdsec", Jail: "crowdsecurity/ssh-bf", Address: "203.0.113.0/24"},
		{Tool: "crowdsec", Jail: "cscli", Address: "203.0.113.50"},
		{Tool: "crowdsec", Jail: "crowdsecurity/ssh-bf", Address: "203.0.113.51"},
	}
	g := func(n string, c int) notifier.SecurityBanGroup { return notifier.SecurityBanGroup{Name: n, Count: c} }
	jails, origins := banGroups("fail2ban", bans)
	if want := []notifier.SecurityBanGroup{g("sshd", 5), g("recidive", 1)}; !slices.Equal(jails, want) {
		t.Errorf("jails %+v", jails)
	}
	// 192.0.2.9 is blocked by two jails but counts once as an origin.
	if want := []notifier.SecurityBanGroup{g("192.0.2.0/24", 2), g("2001:db8:1::/48", 2), g("198.51.100.0/24", 1)}; !slices.Equal(origins, want) {
		t.Errorf("origins %+v", origins)
	}
	// A range and two addresses in it are one origin.
	jails, origins = banGroups("crowdsec", bans)
	if want := []notifier.SecurityBanGroup{g("crowdsecurity/ssh-bf", 2), g("cscli", 1)}; !slices.Equal(jails, want) {
		t.Errorf("scenarios %+v", jails)
	}
	if want := []notifier.SecurityBanGroup{g("203.0.113.0/24", 3)}; !slices.Equal(origins, want) {
		t.Errorf("crowdsec origins %+v", origins)
	}
}

func TestBanGroupsAreCutAndEmptyWithoutBans(t *testing.T) {
	var bans []control.SoftwareBan
	for _, a := range []string{"192.0.2.1", "198.51.100.1", "203.0.113.1", "192.0.3.1", "192.0.4.1", "192.0.5.1", "192.0.6.1"} {
		bans = append(bans, control.SoftwareBan{Tool: "fail2ban", Jail: "sshd", Address: a})
	}
	if _, origins := banGroups("fail2ban", bans); len(origins) != maxBanGroups {
		t.Errorf("origins %+v", origins)
	}
	if jails, origins := banGroups("crowdsec", bans); len(jails)+len(origins) != 0 {
		t.Errorf("%+v %+v", jails, origins)
	}
}
