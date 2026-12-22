package guided

import (
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/hostrestore"
)

func entry(id, kind string, selected bool) hostrestore.Entry {
	return hostrestore.Entry{ID: id, Kind: kind, Name: id, State: hostrestore.New, Selected: selected}
}

func TestTheChoiceInThePlanIsKeptWithTheComparison(t *testing.T) {
	w := started(t)
	plan := hostrestore.Selection{Skip: []string{"cron", "stack:system/shop"}, Add: []string{"hostname"}}
	w.must(w.g.Compared(plan))
	if s := w.want(StepCompare, Done, ""); !slices.Equal(s.Choice.Skip, plan.Skip) || !slices.Equal(s.Choice.Add, plan.Add) {
		t.Fatalf("choice %+v", s.Choice)
	}
	if err := w.g.Compared(hostrestore.Selection{Skip: []string{"etc-disks"}}); err == nil {
		t.Error("a part that no step brings back was taken")
	}
	w.must(w.g.Compared(hostrestore.Selection{}))
	if s := w.want(StepCompare, Done, ""); len(s.Choice.Skip)+len(s.Choice.Add) != 0 {
		t.Errorf("the choice stays: %+v", s.Choice)
	}
}

func TestThePlanPresetsTheEntriesOfItsStepOnly(t *testing.T) {
	services := []hostrestore.Entry{entry("/etc/cron.d/demo", hostchange.ServiceGroupCron, true), entry("/var/spool/cron/crontabs/anna", hostchange.ServiceGroupCrontab, true),
		entry("/etc/hostname", hostchange.ServiceGroupHostname, false), entry("/etc/systemd/system/demo.service", hostchange.ServiceGroupUnit, true)}
	plan := hostrestore.Selection{Skip: []string{"cron", "packages", "deploy-dumps", "stack:system/gone", "stack:system/shop"}, Add: []string{"hostname"}}
	got, unclear := FromPlan(StepServices, plan, services)
	if !slices.Equal(got.Skip, []string{"/etc/cron.d/demo", "/var/spool/cron/crontabs/anna"}) || !slices.Equal(got.Add, []string{"/etc/hostname"}) || len(unclear) != 0 {
		t.Errorf("services: %+v, %v", got, unclear)
	}
	stacks := []hostrestore.Entry{entry(hostchange.RestoreStackID("system", "shop"), hostrestore.KindStack, true), entry(hostchange.RestoreStackID("system", "blog"), hostrestore.KindStack, true)}
	got, unclear = FromPlan(StepStacks, plan, stacks)
	if !slices.Equal(got.Skip, []string{"stack:system/shop"}) || !slices.Equal(unclear, []string{"deploy-dumps", "stack:system/gone"}) {
		t.Errorf("stacks: %+v, %v", got, unclear)
	}
}

// Only a part without entries of its own may have none.
func TestEveryPartOfAStepStandsForEntries(t *testing.T) {
	for part := range planSteps {
		if partEntries[part] == nil && part != "deploy-dumps" {
			t.Errorf("the part %s stands for no entries", part)
		}
	}
}
