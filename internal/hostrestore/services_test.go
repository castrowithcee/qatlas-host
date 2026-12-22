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

func TestDataShowsTheWholeReason(t *testing.T) {
	entries, err := Data(context.Background(), func(context.Context) ([]hostchange.DataCheck, error) {
		return []hostchange.DataCheck{{Path: "/root/.ssh", Here: true, Notes: []string{"holds\x1b the keys that root uses to reach other servers"}}}, nil
	})
	want := "left out by default: add it with --add /root/.ssh; here already: only what is missing is added; holds\uFFFD the keys that root uses to reach other servers"
	if err != nil || len(entries) != 1 || entries[0].Reason != want {
		t.Errorf("%+v, %v", entries, err)
	}
}
