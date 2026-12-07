package tui

import (
	"os"
	"slices"
	"strconv"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
)

func accountGroup(system bool) string {
	if system {
		return ""
	}
	return groupRegular
}

// fixedGroup is a group with a switch of its own, never one of the further groups.
func fixedGroup(name string) bool {
	return name == hostadmin.GroupAdmin || name == hostadmin.GroupDocker || name == hostadmin.GroupQhost
}

// furtherGroupsOf are the groups of a user besides its primary group and the groups of the switches.
func furtherGroupsOf(u hostadmin.User) []string {
	var gs []string
	for _, g := range u.Groups {
		if g != u.PrimaryGroup && !fixedGroup(g) {
			gs = append(gs, g)
		}
	}
	slices.Sort(gs)
	return gs
}

// humanUID is the person behind the interface: under sudo the user that called it, else the user it runs as.
// It is 0 where that is root itself or unknown.
func (m *Model) humanUID() int {
	if m.human != nil {
		return m.human()
	}
	if m.euid() != 0 {
		return os.Getuid()
	}
	uid, err := strconv.Atoi(os.Getenv("SUDO_UID"))
	if err != nil || uid < 0 {
		return 0
	}
	return uid
}
