package recipe

import (
	"strings"
	"testing"
)

func TestOnlyAStateWithASwitchedOffScheduleHasTheNewFormat(t *testing.T) {
	entry := Entry{Origin: OriginInstalled}
	data, err := NewState().With("demo-tool", &entry).Marshal()
	if err != nil || !strings.Contains(string(data), `"format": 2`) {
		t.Fatalf("%s %v", data, err)
	}
	entry.Unscheduled = []Unscheduled{{Timer: "demo-check.timer", Start: true}}
	data, err = NewState().With("demo-tool", &entry).Marshal()
	if err != nil || !strings.Contains(string(data), `"format": 3`) {
		t.Fatalf("%s %v", data, err)
	}
	back, err := ParseState(data)
	if err != nil || len(back.Recipes["demo-tool"].Unscheduled) != 1 || !back.Recipes["demo-tool"].Unscheduled[0].Start {
		t.Fatalf("%+v %v", back, err)
	}
}

func TestOwnStepsAreChecked(t *testing.T) {
	for name, step := range map[string]Step{
		"a timer and a cron script": Unschedule{Timer: "a.timer", Cron: "/etc/cron.daily/a"},
		"neither":                   Unschedule{},
		"a service":                 Unschedule{Timer: "a.service"},
		"a cron script elsewhere":   Unschedule{Cron: "/usr/bin/a"},
		"data outside":              OwnData{Dir: "/etc/demo", Files: []string{"a"}},
		"data root":                 OwnData{Dir: DataRoot, Files: []string{"a"}},
		"data without files":        OwnData{Dir: "/var/lib/demo"},
		"a path as file":            OwnData{Dir: "/var/lib/demo", Files: []string{"../a"}},
		"an own file of qhost":      OwnFile{Path: "/etc/qhost/a", Template: "a.tmpl"},
	} {
		if step.validate() == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}
