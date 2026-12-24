package tui

import (
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// userNamed is the user of the last read with the name; one that is not there yet has an impossible UID, so it is
// neither root nor a system account.
func (m *Model) userNamed(name string) hostadmin.User {
	if u, ok := m.findUser(name); ok {
		return u
	}
	return hostadmin.User{Name: name, UID: -1}
}

// groupNamed is the group of the last read with the name, or one that is only a name.
func (m *Model) groupNamed(name string) hostadmin.Group {
	for _, g := range m.sys.groups {
		if g.Name == name {
			return g
		}
	}
	return hostadmin.Group{Name: name}
}

// hostProposalRisk names why a proposed change is marked red: the Docker right and the access to qhost, which are
// control over the host, and changes of root, system accounts, system groups and system paths, with the sources
// the changes typed by hand use. It is empty for a change of regular accounts, groups and paths only.
func (m *Model) hostProposalRisk(action string, args []string) string {
	if len(args) == 0 {
		return ""
	}
	t := m.text
	var parts []string
	add := func(s string) {
		if s != "" {
			parts = append(parts, s)
		}
	}
	account := func(groups ...string) { add(m.riskOf(m.userNamed(args[0]), groups)) }
	switch action {
	case hostchange.ActionUserSetDocker:
		add(t.Lookup(textRiskSetDocker))
		account()
	case hostchange.ActionUserEnable:
		add(t.Lookup(textRiskEnable))
		account()
	case hostchange.ActionUserCreate:
		if slices.Contains(args[1:], optionDocker) {
			add(t.Lookup(textRiskSetDocker))
		}
		account(createdGroups(args[1:])...)
	case hostchange.ActionUserAddGroups, hostchange.ActionUserRemoveGroups:
		account(args[1:]...)
	case hostchange.ActionGroupCreate, hostchange.ActionGroupDelete, hostchange.ActionGroupRename:
		add(m.groupRisk(m.groupNamed(args[0])))
	case hostchange.ActionGroupSetMembers:
		var names []string
		for _, a := range args[1:] {
			names = append(names, strings.TrimLeft(a, "+-"))
		}
		add(m.membersRisk(m.groupNamed(args[0]), names))
	case hostchange.ActionFolderSetPermissions, hostchange.ActionFolderSetACL:
		if hostchange.IsSystemPath(args[0]) {
			add(t.Lookup(textRiskFolderSystem))
		}
	case hostchange.ActionControlAdmit:
		add(m.deviceRisk(args))
	default:
		account()
	}
	return strings.Join(parts, " ")
}

// createdGroups are the groups the options of user.create name.
func createdGroups(options []string) []string {
	var groups []string
	for _, o := range options {
		if g, ok := strings.CutPrefix(o, "group="); ok {
			groups = append(groups, g)
		}
	}
	return groups
}
