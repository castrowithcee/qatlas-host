package hostchange

import (
	"fmt"
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
)

// firewallCut opens a port first, so that the list is there and right before: the undo writes it for the ports open then.
func firewallCut(t *testing.T, w *fwWorld, r *Runner, action string, args ...string) cutHost {
	t.Helper()
	res, err := r.Apply(t.Context(), ActionFirewallOpen, []string{"9443", "tcp", "demo admin panel"}, nil)
	if err != nil { // open in this fixture, but not in a list yet
		res, err = r.Apply(t.Context(), ActionFirewallOpen, []string{"9444", "tcp", "demo admin panel"}, nil)
	}
	applied(t, res, err)
	h := voluntary(r, w.root, action, "", args...)
	h.state = func(t *testing.T) string {
		ours := []bool{}
		for _, program := range []string{"iptables", "ip6tables"} {
			chain, _ := w.host().dockerUser(t.Context(), program)
			ours = append(ours, chain.QHost)
		}
		released := slices.Clone(w.table.released)
		slices.SortFunc(released, func(a, b hostfirewall.OpenPort) int { return a.Port - b.Port })
		for _, l := range w.firewalld.ports {
			slices.Sort(l)
		}
		return files(t, w.root) + fmt.Sprint(w.firewalld.ports, ours, w.table.loaded, w.table.active, w.table.enabled, released)
	}
	return h
}

func firewallCutHosts() map[string]func(t *testing.T) cutHost {
	return map[string]func(t *testing.T) cutHost{
		"firewall.open, ufw": func(t *testing.T) cutHost {
			w, r := newFirewallFixture(t, fwUFW)
			return firewallCut(t, w, r, ActionFirewallOpen, "8080", "tcp", "demo shop")
		},
		"firewall.close, ufw": func(t *testing.T) cutHost {
			w, r := newFirewallFixture(t, fwUFW)
			return firewallCut(t, w, r, ActionFirewallClose, "9443", "tcp")
		},
		"firewall.open, containers": func(t *testing.T) cutHost {
			w, r := newContainerFixture(t)
			res, err := r.Apply(t.Context(), ActionFirewallContainers, nil, nil)
			applied(t, res, err)
			return firewallCut(t, w, r, ActionFirewallOpen, "8081", "tcp", "demo shop")
		},
		"firewall.close, containers": func(t *testing.T) cutHost {
			w, r := newContainerFixture(t)
			res, err := r.Apply(t.Context(), ActionFirewallContainers, nil, nil)
			applied(t, res, err)
			return firewallCut(t, w, r, ActionFirewallClose, "8080", "tcp")
		},
		"firewall.open, firewalld": func(t *testing.T) cutHost {
			w, r := newFirewalldFixture(t)
			return firewallCut(t, w, r, ActionFirewallOpen, "8080", "tcp", "demo shop")
		},
		"firewall.close, firewalld": func(t *testing.T) cutHost {
			w, r := newFirewalldFixture(t)
			return firewallCut(t, w, r, ActionFirewallClose, "9443", "tcp")
		},
		"firewall.open, table": func(t *testing.T) cutHost {
			w, r := newTableFixture(t)
			res, err := r.Apply(t.Context(), ActionFirewallContainers, nil, nil)
			applied(t, res, err)
			return firewallCut(t, w, r, ActionFirewallOpen, "8081", "tcp", "demo shop")
		},
		"firewall.close, table": func(t *testing.T) cutHost {
			w, r := newTableFixture(t)
			res, err := r.Apply(t.Context(), ActionFirewallContainers, nil, nil)
			applied(t, res, err)
			return firewallCut(t, w, r, ActionFirewallClose, "8080", "tcp")
		},
	}
}

func firewallSetupCutHosts() map[string]func(t *testing.T) cutHost {
	return map[string]func(t *testing.T) cutHost{
		"firewall.containers, ufw": func(t *testing.T) cutHost {
			w, r := newContainerFixture(t)
			return firewallCut(t, w, r, ActionFirewallContainers)
		},
		"firewall.containers, firewalld": func(t *testing.T) cutHost {
			w, r := newTableFixture(t)
			return firewallCut(t, w, r, ActionFirewallContainers)
		},
		"firewall.takeover-setup": func(t *testing.T) cutHost {
			w, r := newTakeoverFixture(t, nftTakeover())
			h := voluntary(r, w.root, ActionFirewallTakeoverSetup, "", takeoverArgs...)
			h.state = func(t *testing.T) string { return files(t, w.root) + fmt.Sprint(w.units) }
			return h
		},
		"firewall.takeover-setup, service off": func(t *testing.T) cutHost {
			w, r := newTakeoverFixture(t, nftTakeover())
			w.units["ufw.service"], w.ufwActive = "disabled", false
			h := voluntary(r, w.root, ActionFirewallTakeoverSetup, "", takeoverArgs...)
			h.state = func(t *testing.T) string { return files(t, w.root) + fmt.Sprint(w.units) }
			return h
		},
		"firewall.open-from": func(t *testing.T) cutHost {
			u, r := newFromRunner(t)
			return voluntary(r, u.root, ActionFirewallOpenFrom, "", "192.0.2.0/24", "8080", "tcp", "demo service")
		},
		"firewall.close-from": func(t *testing.T) cutHost {
			u, r := newFromRunner(t)
			res, err := r.Apply(t.Context(), ActionFirewallOpenFrom, []string{"192.0.2.0/24", "8080", "tcp", "demo service"}, nil)
			applied(t, res, err)
			return voluntary(r, u.root, ActionFirewallCloseFrom, "", "192.0.2.0/24", "8080", "tcp")
		},
	}
}

func reasonCutHosts() map[string]func(t *testing.T) cutHost {
	return map[string]func(t *testing.T) cutHost{
		"fail2ban.unban": func(t *testing.T) cutHost {
			r, j := newJailsRunner(t)
			h := voluntary(r, "", ActionFail2banUnban, "", "sshd", "192.0.2.7")
			h.state = func(*testing.T) string {
				bans := map[string]int{}
				for jail, list := range j.bans {
					for _, a := range list {
						bans[jail+" "+a]++
					}
				}
				return fmt.Sprint(bans)
			}
			return h
		},
		"crowdsec.unban": func(t *testing.T) cutHost {
			r, d := newDecisionsRunner(t)
			h := voluntary(r, "", ActionCrowdSecUnban, "", "192.0.2.7")
			h.state = func(*testing.T) string {
				out := ""
				for _, a := range []string{"192.0.2.7", "198.51.100.0/24"} {
					_, banned := d.bans[a]
					out += fmt.Sprintln(a, banned)
				}
				return out
			}
			return h
		},
		"firewall.reason-set": func(t *testing.T) cutHost {
			w, r := newReasonFixture(t, "plesk")
			return voluntary(r, w.root, ActionFirewallReasonSet, "", "8443", "tcp", "panel of the demo host")
		},
		"firewall.reason-set, ufw": func(t *testing.T) cutHost {
			w, r := newUFWReasonFixture(t)
			return firewallCut(t, w, r, ActionFirewallReasonSet, "8443", "tcp", "panel of the demo host")
		},
		"firewall.reason-remove": func(t *testing.T) cutHost {
			w, r := newReasonFixture(t, "plesk")
			mkfile(t, w.path(hostfirewall.ReasonsFile), string(hostfirewall.ReasonsFileContent([]hostfirewall.PortReason{
				{Port: 443, Protocol: "tcp", Reason: "stays"}, {Port: 8443, Protocol: "tcp", Reason: "goes"}})), 0o640)
			return voluntary(r, w.root, ActionFirewallReasonRemove, "", "8443", "tcp")
		},
	}
}

func securityCutHosts() map[string]func(t *testing.T) cutHost {
	return map[string]func(t *testing.T) cutHost{
		"security.accept": func(t *testing.T) cutHost {
			w, r := newSecurityFixture(t)
			return voluntary(r, w.root, ActionSecurityAccept, "", "ssh.password", "VPN only")
		},
		"security.reaction": func(t *testing.T) cutHost {
			w, r := newSecurityFixture(t)
			return voluntary(r, w.root, ActionSecurityReaction, "", "on")
		},
		"security.reaction, longer": func(t *testing.T) cutHost {
			w, r := newSecurityFixture(t)
			res, err := r.Apply(t.Context(), ActionSecurityReaction, []string{"on"}, nil)
			applied(t, res, err)
			return voluntary(r, w.root, ActionSecurityReaction, "", "on", "24h")
		},
		"security.unaccept": func(t *testing.T) cutHost {
			w, r := newSecurityFixture(t)
			for _, id := range []string{"ssh.password", "admin:demo-user"} {
				res, err := r.Apply(t.Context(), ActionSecurityAccept, []string{id, "VPN only"}, nil)
				applied(t, res, err)
			}
			return voluntary(r, w.root, ActionSecurityUnaccept, "", "ssh.password")
		},
	}
}

func serviceCutHosts() map[string]func(t *testing.T) cutHost {
	out := map[string]func(t *testing.T) cutHost{}
	for action, unit := range map[string]string{ActionServiceStart: "demo-idle.service", ActionServiceStop: "demo-web.service",
		ActionServiceEnable: "demo-idle.service", ActionServiceDisable: "demo-web.service"} {
		out[action] = func(t *testing.T) cutHost {
			f := newServiceFixture(t)
			h := voluntary(f.runner, "", action, "", unit)
			h.state = func(*testing.T) string { return fmt.Sprint(f.sd.units) }
			return h
		}
	}
	return out
}
