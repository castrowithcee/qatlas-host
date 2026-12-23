package hostchange

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
)

// firewalld takes a new or deleted policy into the running firewall only with a reload. A reload keeps open connections,
// the interfaces of the zones and the table of qhost, and Docker writes its rules again when firewalld reports it, but it
// drops whatever somebody changed in the running firewall only, such as the bans of a tool. reloadFirewalld therefore
// reads those differences first and makes them again in the running firewall.
//
// shortcut: direct rules that stand in the running firewall only are not read, add them when a tool is found that needs
// them; an entry with a timeout stays without it until the next reload.

// firewalldKinds are the lists of a zone or policy with the option of firewall-cmd that adds or removes a value.
var firewalldKinds = []struct{ list, option string }{
	{"sources", "source"}, {"services", "service"}, {"ports", "port"}, {"protocols", "protocol"}, {"source-ports", "source-port"},
	{"forward-ports", "forward-port"}, {"icmp-blocks", "icmp-block"}, {"rich rules", "rich-rule"},
	{"ingress-zones", "ingress-zone"}, {"egress-zones", "egress-zone"},
}

// firewalldSwitches are the settings that are yes or no.
var firewalldSwitches = []string{"forward", "masquerade", "icmp-block-inversion"}

// firewallCmd runs firewall-cmd as root for a built-in step and puts what it says into the error.
func firewallCmd(ctx context.Context, env hostfirewall.Env, args ...string) error {
	_, err := env.Run(ctx, hostfirewall.FirewallCmd, args...)
	if err == nil {
		return nil
	}
	err = fmt.Errorf("firewall-cmd %s: %w", strings.Join(args, " "), err)
	var ee *exec.ExitError
	if errors.As(err, &ee) && len(ee.Stderr) > 0 {
		err = fmt.Errorf("%w: %s", err, strings.TrimSpace(string(ee.Stderr)))
	}
	return err
}

func reloadFirewalld(ctx context.Context, env hostfirewall.Env) error {
	again, err := runtimeOnlyChanges(ctx, env)
	if err != nil {
		return err
	}
	if err := firewallCmd(ctx, env, "--reload"); err != nil {
		return err
	}
	var errs []error
	for _, args := range again {
		errs = append(errs, firewallCmd(ctx, env, args...))
	}
	return errors.Join(errs...)
}

// runtimeOnlyChanges are the arguments of firewall-cmd that turn the permanent configuration into the running one, for the
// zones and policies that both have.
func runtimeOnlyChanges(ctx context.Context, env hostfirewall.Env) ([][]string, error) {
	var out [][]string
	for _, of := range []struct {
		option string
		read   func(context.Context, hostfirewall.Env, bool) ([]hostfirewall.FirewalldObject, error)
	}{{"--zone=", hostfirewall.FirewalldZones}, {"--policy=", hostfirewall.FirewalldPolicies}} {
		running, err := of.read(ctx, env, false)
		if err != nil {
			return nil, err
		}
		permanent, err := of.read(ctx, env, true)
		if err != nil {
			return nil, err
		}
		for _, r := range running {
			if p, ok := hostfirewall.FindFirewalld(permanent, r.Name); ok {
				out = append(out, firewalldDifference(of.option+r.Name, r.Items, p.Items)...)
			}
		}
	}
	return out, nil
}

// firewalldDifference removes before it adds: firewalld skips a port that a range still contains, and removing the port
// afterwards would split the range just added.
func firewalldDifference(object string, running, permanent map[string][]string) [][]string {
	var out [][]string
	for _, k := range firewalldKinds {
		removed := false
		for _, v := range permanent[k.list] {
			if !slices.Contains(running[k.list], v) {
				out, removed = append(out, []string{object, "--remove-" + k.option + "=" + v}), true
			}
		}
		// firewalld takes a removed port or range out of every range around it, so each one is added again.
		again := removed && (k.list == "ports" || k.list == "source-ports")
		for _, v := range running[k.list] {
			if again || !slices.Contains(permanent[k.list], v) {
				out = append(out, []string{object, "--add-" + k.option + "=" + v})
			}
		}
	}
	for _, s := range firewalldSwitches {
		if slices.Equal(running[s], permanent[s]) {
			continue
		}
		op := "--remove-"
		if slices.Equal(running[s], []string{"yes"}) {
			op = "--add-"
		}
		out = append(out, []string{object, op + s})
	}
	return out
}
