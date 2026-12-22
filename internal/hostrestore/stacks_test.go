package hostrestore

import (
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/hostdescription"
)

func TestStacksTakesOnlyThoseThatWaitAndNamesTheOthers(t *testing.T) {
	old := hostdescription.Description{Needs: hostdescription.Needs{Stacks: []hostdescription.StackLoad{{Engine: "system", Stack: "shop"}, {Engine: "rootless:bob", Stack: "wiki"}}}}
	entries := Stacks(old, []StackHere{{Engine: "system", Name: "shop", Waits: true}, {Engine: "system", Name: "mail"}}, []string{"the deploy service of bob could not be asked"})
	if got := Chosen(entries); !slices.Equal(got, []string{"stack:system/shop"}) {
		t.Errorf("chosen: %v", got)
	}
	for i, want := range []string{"is stopped here", "REPLACES its data", "restore-deploy first", "could not be asked"} {
		if !strings.Contains(entries[i].Reason, want) {
			t.Errorf("%+v does not say %q", entries[i], want)
		}
	}
	added, err := Selection{Add: []string{"stack:system/mail"}}.Apply(entries)
	if err != nil || len(Chosen(added)) != 2 {
		t.Errorf("%v %v", Chosen(added), err)
	}
	if _, err := (Selection{Add: []string{"stack:rootless:bob/wiki"}}).Apply(entries); err == nil {
		t.Error("a stack that is not here was taken")
	}
}
