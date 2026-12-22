package tui

import (
	"slices"
	"strconv"
	"strings"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/firstsetup"
)

// The rows, sentences and keys of the optional steps of the first setup.

// fsOptionalRows are the rows of the optional steps below the required ones. A row of the firewall for containers
// shows only while that step is open: most hosts have no Docker.
func (m *Model) fsOptionalRows() []fsRow {
	s := &m.sec.setup
	rows := []fsRow{{textFsRowFirewall, m.fsOptValue(firstsetup.StepFirewall), s.st.Done(firstsetup.StepFirewall)}}
	if !s.st.Done(firstsetup.StepContainers) {
		rows = append(rows, fsRow{textFsRowContainers, m.fsOptValue(firstsetup.StepContainers), false})
	}
	if !s.st.Done(firstsetup.StepRestore) {
		rows = append(rows, fsRow{textFsRowRestore, m.fsOptValue(firstsetup.StepRestore), false})
	}
	return append(rows,
		fsRow{textFsRowUpdates, m.fsOptValue(firstsetup.StepUpdates), s.st.Done(firstsetup.StepUpdates)},
		fsRow{textFsRowBans, m.fsOptValue(firstsetup.StepBans), s.st.Done(firstsetup.StepBans)},
		fsRow{textFsRowAreas, m.fsOptValue(firstsetup.StepAreas), s.st.Done(firstsetup.StepAreas)})
}

// fsOptValue is the state of an optional step: what is there, that it is skipped, or open.
func (m *Model) fsOptValue(step firstsetup.Step) string {
	t, s := m.text, &m.sec.setup
	st := s.st
	if !st.Done(step) {
		if s.skipped[step] {
			return t.Lookup(textFsSkipped)
		}
		return t.Lookup(textFsOpen)
	}
	switch {
	case step == firstsetup.StepFirewall && st.UFW:
		return t.Lookup(textFsFwOn)
	case step == firstsetup.StepFirewall && st.Firewalld:
		return t.Lookup(textFsFwOnFwd)
	case step == firstsetup.StepFirewall && st.OtherFirewall != "":
		return t.Lookup(textFsFwOther, st.OtherFirewall)
	case step == firstsetup.StepUpdates && st.Auto.Active:
		return t.Lookup(textAutoOn)
	case step == firstsetup.StepBans && st.BanTool != "":
		return st.BanTool
	case step == firstsetup.StepAreas:
		return t.Lookup(textFsAreasChosen)
	}
	return t.Lookup(textFsNotHere)
}

func (m *Model) fsSSHPorts() string {
	ports := make([]string, len(m.sec.setup.st.Ports))
	for i, p := range m.sec.setup.st.Ports {
		ports[i] = strconv.Itoa(p)
	}
	return strings.Join(ports, ", ")
}

// fsOfferTexts are the sentences of the optional step offered: what it does, then what follows.
func (m *Model) fsOfferTexts(acts []firstsetup.Action) []string {
	t, st := m.text, m.sec.setup.st
	switch m.fsOffered() {
	case firstsetup.StepPort:
		return []string{t.Lookup(textFsComplete, st.Admin), t.Lookup(textFsPortOffer)}
	case firstsetup.StepFirewall:
		return []string{t.Lookup(textFsFirewall, st.Firewall, m.fsSSHPorts()), t.Lookup(textFsFirewallThen, sshRevertAfter)}
	case firstsetup.StepContainers:
		return []string{t.Lookup(textFsContainers), t.Lookup(textFsContainersThen)}
	case firstsetup.StepRestore:
		return []string{t.Lookup(textFsRestore), t.Lookup(textFsRestoreThen)}
	case firstsetup.StepUpdates:
		if len(acts) == 0 {
			return []string{t.Lookup(textFsUpdatesNoPlace, m.sec.setup.sched.Problem), t.Lookup(textFsUpdatesLater)}
		}
		return []string{t.Lookup(textFsUpdates), t.Lookup(textFsUpdatesThen)}
	case firstsetup.StepBans:
		return []string{t.Lookup(textFsBans), t.Lookup(textFsBansThen, fail2banDefault("maxretry"), fail2banDefault("findtime"), fail2banDefault("bantime"))}
	}
	return []string{t.Lookup(textFsAreas), t.Lookup(textFsAreasThen)}
}

// fsOfferKey is the label of the key that runs the offered step; empty where there is nothing to run.
func (m *Model) fsOfferKey(runnable bool) kittui.TextID {
	switch m.fsOffered() {
	case firstsetup.StepPort:
		return textKeySSHPort
	case firstsetup.StepFirewall:
		return textKeyFsFirewall
	case firstsetup.StepContainers:
		return textKeyFsContainers
	case firstsetup.StepRestore:
		return textKeyFsRestore
	case firstsetup.StepUpdates:
		if runnable {
			return textKeyFsUpdates
		}
	case firstsetup.StepBans:
		return textKeyFsBans
	case firstsetup.StepAreas:
		if m.sec.setup.src.SetArea != nil {
			return textKeyFsAreas
		}
	}
	return ""
}

// fsOpenWays say where to do an open step later.
var fsOpenWays = map[firstsetup.Step]kittui.TextID{
	firstsetup.StepPort: textFsWayPort, firstsetup.StepFirewall: textFsWayFirewall, firstsetup.StepContainers: textFsWayContainers,
	firstsetup.StepUpdates: textFsWayUpdates, firstsetup.StepBans: textFsWayBans, firstsetup.StepAreas: textFsWayAreas,
}

// fsSummary closes the setup: what is still open with the way to it, then backups and the VPN.
func (m *Model) fsSummary() []string {
	t, st := m.text, m.sec.setup.st
	out := []string{t.Lookup(textFsComplete, st.Admin)}
	// The restore from a backup is an offer, nothing the setup still lacks.
	open := slices.DeleteFunc(st.Open(), func(step firstsetup.Step) bool { return step == firstsetup.StepRestore })
	if len(open) == 0 {
		out = append(out, t.Lookup(textFsNothing))
	} else {
		lines := []string{t.Lookup(textFsStillOpen)}
		for _, step := range open {
			lines = append(lines, "- "+t.Lookup(fsOpenWays[step]))
		}
		out = append(out, strings.Join(lines, "\n"))
	}
	return append(out, t.Lookup(textFsMore))
}
