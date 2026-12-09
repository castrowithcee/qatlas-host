package firewall

import (
	"context"
	"io/fs"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
)

// detection is what is known of the firewall without reading rules, or from them when root reads them. loaded holds
// the rules when finding the kind read them already.
type detection struct {
	kind   Kind
	notes  []Note
	loaded *rulesets
}

// detect finds the firewall that leads the host, in this order: the firewall module of Plesk, ufw, firewalld, the
// nftables service and, only as root, rules loaded by hand. Without root a host that none of these leads is
// reported as without firewall, with the note that loaded rules stay out of sight.
func detect(ctx context.Context, env Env) detection {
	if hostfirewall.PleskLeads(env.FS) {
		return detection{kind: KindPlesk, notes: []Note{{Code: NotePlesk}}}
	}
	if hostfirewall.UFWEnabled(ctx, env) {
		return detection{kind: KindUFW}
	}
	var notes []Note
	if packageInstalled(env.FS, "ufw") {
		notes = append(notes, Note{Code: NoteUFWOff})
	}
	if hostfirewall.ServiceActive(ctx, env, "firewalld") {
		return detection{kind: KindFirewalld, notes: notes}
	}
	if hostfirewall.ServiceActive(ctx, env, "nftables") {
		return detection{kind: KindNftables, notes: notes}
	}
	if !env.Root() {
		return detection{kind: KindNone, notes: append(notes, Note{Code: NoteNoneNoRoot})}
	}
	if kind, rs := handLoaded(ctx, env); kind != KindNone {
		return detection{kind: kind, notes: append(notes, Note{Code: NoteHandLoaded}), loaded: rs}
	}
	return detection{kind: KindNone, notes: append(notes, Note{Code: NoteNone}), loaded: &rulesets{v4: &ruleset{accept: true}, v6: &ruleset{accept: true}}}
}

func exists(fsys fs.FS, name string) bool {
	_, err := fs.Stat(fsys, name)
	return err == nil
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
