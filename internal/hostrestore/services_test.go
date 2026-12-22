package hostrestore

import (
	"context"
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

func TestServicesLeavesOutByDefaultAndNeverTakesTheRest(t *testing.T) {
	entries, err := Services(context.Background(), func(context.Context) ([]hostchange.ServiceCheck, error) {
		return []hostchange.ServiceCheck{
			{Path: "/etc/hosts", Group: hostchange.ServiceGroupHosts, Here: true},
			{Path: "/etc/sudoers.d/anna", Group: hostchange.ServiceGroupSudo, Off: true},
			{Path: "/etc/nginx", Group: hostchange.ServiceGroupPackaged, Off: true, Problem: "its package is not installed here"},
			{Path: "not-covered", Group: hostchange.ServiceGroupInfo, Problem: "not taken over: /etc/demo\x1b, /etc/other"},
		}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := Chosen(entries); !slices.Equal(got, []string{"/etc/hosts"}) {
		t.Errorf("chosen: %v", got)
	}
	if entries[2].State != Unusable || entries[3].State != Unusable || entries[3].Reason != "not taken over: /etc/demo\uFFFD, /etc/other" {
		t.Errorf("entries: %+v", entries[2:])
	}
}
