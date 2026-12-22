package guided

import (
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/hostrestore"
)

// The choice in the plan of the comparison is kept with its step, so that the later steps start from it also in a new
// login. It names the parts that differ from what the plan presets.

// Compared marks the comparison as done and keeps the choice in its plan.
func (g Guide) Compared(plan hostrestore.Selection) error {
	for _, part := range append(slices.Clone(plan.Skip), plan.Add...) {
		if _, ok := StepOf(part); !ok {
			return hostchange.Argf("the plan has no part %q that a step brings back", part)
		}
	}
	if err := g.Finish(StepCompare); err != nil {
		return err
	}
	return g.store().edit(func(p *progress) (*progress, error) {
		if p == nil || p.Steps[StepCompare] == nil {
			return nil, ErrNotStarted
		}
		p.Steps[StepCompare].Choice = plan
		return p, nil
	})
}

func ofKind(kinds ...string) func(hostrestore.Entry) bool {
	return func(e hostrestore.Entry) bool { return slices.Contains(kinds, e.Kind) }
}

func below(prefixes ...string) func(hostrestore.Entry) bool {
	return func(e hostrestore.Entry) bool {
		return slices.ContainsFunc(prefixes, func(p string) bool { return strings.HasPrefix(e.ID, p) })
	}
}

// partEntries says which entries of its step a part of the plan stands for. A part that is missing has no entries of
// its own.
var partEntries = map[string]func(hostrestore.Entry) bool{
	"package-sources": ofKind(hostrestore.KindSource), "packages": ofKind(hostrestore.KindPackage),
	"docker-config": ofKind(hostrestore.KindDockerConfig), "recipe-tools": ofKind(hostrestore.KindRecipe),
	"accounts": below(""),
	"home":     below("/home/"), "root-home": below("/root/"), "srv-opt": below("/srv/", "/opt/"), "usr-local": below("/usr/local/"),
	"cron": ofKind(hostchange.ServiceGroupCron, hostchange.ServiceGroupCrontab), "sysctl": ofKind(hostchange.ServiceGroupKernel),
	"timezone": ofKind(hostchange.ServiceGroupLocale), "sudo": ofKind(hostchange.ServiceGroupSudo), "hosts": ofKind(hostchange.ServiceGroupHosts),
	"hostname": ofKind(hostchange.ServiceGroupHostname), "own-units": ofKind(hostchange.ServiceGroupUnit),
	"package-services": ofKind(hostchange.ServiceGroupPackaged), "wireguard": ofKind(hostchange.ServiceGroupWireGuard),
	"qhost-state": ofKind(hostchange.RestoreKindState), "vault": ofKind(hostchange.RestoreKindVault), "qhost-config": ofKind(hostchange.RestoreKindConfig),
	"metrics-copy": ofKind(hostchange.RestoreKindMetrics), "journal": ofKind(hostchange.RestoreKindJournal),
	"deploy-state": below(""), "stacks": below(""),
	"firewall": below(""), "ssh-host-keys": below(hostchange.RestoreSSHKeys), "ssh-config": below(hostchange.RestoreSSHSetting), "control-keys": below(""),
}

// entriesOf are the IDs of the new entries a part stands for; found says that the part has entries, also present ones.
func entriesOf(part string, entries []hostrestore.Entry) (ids []string, found bool) {
	match := partEntries[part]
	if strings.HasPrefix(part, "stack:") {
		match = func(e hostrestore.Entry) bool { return e.ID == part }
	}
	if match == nil {
		return nil, false
	}
	for _, e := range entries {
		if !match(e) {
			continue
		}
		found = true
		if e.State == hostrestore.New {
			ids = append(ids, e.ID)
		}
	}
	return ids, found
}

// FromPlan is the choice among the entries of a step that follows from the choice in the plan. unclear are the parts
// left out in the plan that no entry of the step stands for, so a person looks at them.
func FromPlan(step ID, plan hostrestore.Selection, entries []hostrestore.Entry) (choice hostrestore.Selection, unclear []string) {
	chosen := hostrestore.Chosen(entries)
	for _, part := range plan.Add {
		if id, ok := StepOf(part); ok && id == step {
			ids, _ := entriesOf(part, entries)
			chosen = append(chosen, ids...)
		}
	}
	for _, part := range plan.Skip {
		if id, ok := StepOf(part); !ok || id != step {
			continue
		}
		ids, found := entriesOf(part, entries)
		if !found {
			unclear = append(unclear, part)
		}
		chosen = slices.DeleteFunc(chosen, func(id string) bool { return slices.Contains(ids, id) })
	}
	return hostrestore.Choose(entries, chosen), unclear
}
