package service

import (
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

func TestBlockedPorts(t *testing.T) {
	st := stacks.Stack{Ports: []stacks.ServicePorts{
		{Service: "web", Host: []int{80, 8080, 9000}, Reachable: []int{80, 9000}},
		{Service: "db", Host: []int{5432}, Reachable: []int{5432}},
	}}
	open := []hostfirewall.OpenPort{{Port: 80, Protocol: "tcp"}, {Port: 5432, Protocol: "udp"}, {Port: 9000, Protocol: "udp"}}
	for _, c := range []struct {
		name string
		list hostfirewall.PortsList
		want []int
	}{
		{"on, closed ports", hostfirewall.PortsList{Exists: true, Ports: open, Containers: hostfirewall.ContainersOn}, []int{5432, 9000}},
		{"on, all open", hostfirewall.PortsList{Exists: true, Containers: hostfirewall.ContainersOn,
			Ports: append(slices.Clone(open), hostfirewall.OpenPort{Port: 9000, Protocol: "tcp"}, hostfirewall.OpenPort{Port: 5432, Protocol: "tcp"})}, nil},
		{"off", hostfirewall.PortsList{Exists: true, Ports: open, Containers: hostfirewall.ContainersOff}, nil},
		{"unknown, format 1", hostfirewall.PortsList{Exists: true, Ports: open}, nil},
		{"no file or unreadable", hostfirewall.PortsList{}, nil},
	} {
		if got := blockedPorts(c.list, st); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}
