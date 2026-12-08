package firewall

import (
	"bufio"
	"bytes"
	"context"
	"io/fs"
	"strings"
)

// detection is what is known of the firewall without reading rules, or from them when root reads them. loaded holds
// the rules when finding the kind read them already.
type detection struct {
	kind   Kind
	notes  []string
	loaded *rulesets
}

// detect finds the firewall that leads the host, in this order: the firewall module of Plesk, ufw, firewalld, the
// nftables service and, only as root, rules loaded by hand. Without root a host that none of these leads is
// reported as without firewall, with the note that loaded rules stay out of sight.
func detect(ctx context.Context, env Env) detection {
	if pleskFirewall(env.FS) {
		return detection{kind: KindPlesk, notes: []string{"Plesk leads this firewall: qhost only assesses it and changes it only after you take it over"}}
	}
	if ufwEnabled(ctx, env) {
		return detection{kind: KindUFW}
	}
	var notes []string
	if packageInstalled(env.FS, "ufw") {
		notes = append(notes, "ufw is installed but turned off")
	}
	if serviceActive(ctx, env, "firewalld") {
		return detection{kind: KindFirewalld, notes: notes}
	}
	if serviceActive(ctx, env, "nftables") {
		return detection{kind: KindNftables, notes: notes}
	}
	if !env.root() {
		return detection{kind: KindNone, notes: append(notes, "no firewall service is active; rules loaded by hand are visible only to root")}
	}
	if kind, rs := handLoaded(ctx, env); kind != KindNone {
		return detection{kind: kind, notes: append(notes, "the rules were loaded by hand or by another tool, no firewall service leads them"), loaded: rs}
	}
	return detection{kind: KindNone, notes: append(notes, "no firewall is active"), loaded: &rulesets{v4: &ruleset{accept: true}, v6: &ruleset{accept: true}}}
}

func pleskFirewall(fsys fs.FS) bool {
	if !exists(fsys, "usr/local/psa") {
		return false
	}
	return exists(fsys, "opt/psa/var/modules/firewall") || exists(fsys, "usr/local/psa/var/modules/firewall")
}

func exists(fsys fs.FS, name string) bool {
	_, err := fs.Stat(fsys, name)
	return err == nil
}

// ufwEnabled reads /etc/ufw/ufw.conf, which anyone can read, and falls back on the service.
func ufwEnabled(ctx context.Context, env Env) bool {
	if data, err := fs.ReadFile(env.FS, "etc/ufw/ufw.conf"); err == nil {
		sc := bufio.NewScanner(bytes.NewReader(data))
		for sc.Scan() {
			if k, v, ok := strings.Cut(strings.TrimSpace(sc.Text()), "="); ok && k == "ENABLED" {
				return strings.EqualFold(strings.Trim(v, `"' `), "yes") && serviceActive(ctx, env, "ufw")
			}
		}
	}
	return serviceActive(ctx, env, "ufw")
}

// serviceActive asks systemd, which tells the state of a unit to anyone.
func serviceActive(ctx context.Context, env Env, unit string) bool {
	if env.Run == nil {
		return false
	}
	out, _ := env.Run(ctx, "systemctl", "is-active", unit)
	return strings.TrimSpace(string(out)) == "active"
}

// packageInstalled reads the package database of dpkg.
func packageInstalled(fsys fs.FS, name string) bool {
	data, err := fs.ReadFile(fsys, "var/lib/dpkg/status")
	if err != nil {
		return false
	}
	for _, block := range strings.Split(string(data), "\n\n") {
		if strings.HasPrefix(block, "Package: "+name+"\n") && strings.Contains(block, "\nStatus: install ok installed") {
			return true
		}
	}
	return false
}

// handLoaded looks, as root, for nftables or iptables rules on the input path that do something.
func handLoaded(ctx context.Context, env Env) (Kind, *rulesets) {
	if env.Run == nil {
		return KindNone, nil
	}
	if rs, err := nftRules(ctx, env); err == nil && rs.v4.significant() {
		return KindNftables, rs
	}
	if rs, err := iptablesRules(ctx, env); err == nil && rs.v4.significant() {
		return KindIptables, rs
	}
	return KindNone, nil
}
