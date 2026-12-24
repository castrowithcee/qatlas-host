package tui

import (
	"strings"
	"time"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
)

// The building block ssh of a profile: its differences in words, and the steps with the deadline and the notes they have
// on Security > SSH.

// sshDrift translates the differences of SSH. The reason why an action refuses the host is shown as the action gives it.
func (m *Model) sshDrift(message string) string {
	parts := strings.Split(message, "; ")
	for i, p := range parts {
		parts[i] = kittui.Escape(p)
		for text, id := range map[string]kittui.TextID{profile.SSHNotHardened: textDriftSSHOpen, profile.SSHNeedsAdmin: textDriftSSHAdmin,
			profile.SSHStaysHardened: textDriftSSHStays} {
			if p == text {
				parts[i] = m.text.Lookup(id)
			}
		}
		for prefix, id := range map[string]kittui.TextID{profile.SSHPortDiffers: textDriftSSHPort, profile.SSHPortWaits: textDriftSSHWaits,
			profile.SSHHardenByHand: textDriftSSHHardenHand, profile.SSHPortByHand: textDriftSSHPortHand} {
			if value, ok := strings.CutPrefix(p, prefix); ok {
				parts[i] = m.text.Lookup(id, kittui.Escape(value))
			}
		}
		if value, ok := strings.CutPrefix(p, profile.SSHPortUnfinished); ok {
			if at, err := time.Parse(time.RFC3339, value); err == nil {
				value = at.In(m.loc).Format(lastRunLayout)
			}
			parts[i] = m.text.Lookup(textDriftSSHUnfinished, kittui.Escape(value))
		}
	}
	return strings.Join(parts, ". ")
}

// sshStep gives the question of a step of SSH the deadline and the notes of Security > SSH.
func (m *Model) sshStep(step control.ProfileStep, a *hostAsk) {
	t := m.text
	warn := func(text string) { a.lead = append(a.lead, kittui.DialogLine{Text: text, Style: kittui.StyleWarn}) }
	switch step.Action {
	case hostchange.ActionSSHHarden:
		a.lead = append(a.lead, m.sshHardenLead()...)
		a.revertAfter = sshRevertAfter
		warn(t.Lookup(textAskSSHBack, sshRevertAfter))
	case hostchange.ActionSSHPort:
		port := step.Args[0]
		a.revertAfter = sshRevertAfter
		a.lead = append(a.lead, kittui.DialogLine{Text: t.Lookup(textAskSSHPort, port)})
		warn(t.Lookup(textAskSSHPortBack, port, sshRevertAfter))
		warn(t.Lookup(textSecPortProvider))
		a.doneBack = func(id string) string { return t.Lookup(textHostDoneBackPort, id, sshRevertAfter, port) }
	case hostchange.ActionSSHPortFinish:
		a.lead = append(a.lead, kittui.DialogLine{Text: t.Lookup(textAskSSHFinishWhat, step.Args[0])})
		warn(t.Lookup(textDriftSSHOldPort))
	}
}

const (
	textDriftSSHOpen       kittui.TextID = "drift.ssh.open"
	textDriftSSHAdmin      kittui.TextID = "drift.ssh.admin"
	textDriftSSHStays      kittui.TextID = "drift.ssh.stays"
	textDriftSSHPort       kittui.TextID = "drift.ssh.port"
	textDriftSSHWaits      kittui.TextID = "drift.ssh.waits"
	textDriftSSHUnfinished kittui.TextID = "drift.ssh.unfinished"
	textDriftSSHHardenHand kittui.TextID = "drift.ssh.hardenbyhand"
	textDriftSSHPortHand   kittui.TextID = "drift.ssh.portbyhand"
	textDriftSSHOldPort    kittui.TextID = "drift.ssh.oldport"
)

func profileSSHEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textDriftSSHOpen:       "SSH is not hardened",
		textDriftSSHAdmin:      "SSH is not hardened, an administrator with a password and an SSH key comes first",
		textDriftSSHStays:      "SSH is hardened and stays so, although the profile says harden: false",
		textDriftSSHPort:       "SSH port %s",
		textDriftSSHWaits:      "SSH waits for a new login on port %s that confirms it",
		textDriftSSHUnfinished: "The change of the SSH port did not finish. The host takes it back at %s, Host > Changes lets you do it earlier",
		textDriftSSHHardenHand: "SSH cannot be hardened now: %s",
		textDriftSSHPortHand:   "The SSH port cannot be changed now: %s",
		textDriftSSHOldPort:    "The old port stays open in the firewall. Close it under Security > Firewall and at your provider afterwards.",
	}
}

func profileSSHGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textDriftSSHOpen:       "SSH ist nicht gehärtet",
		textDriftSSHAdmin:      "SSH ist nicht gehärtet, zuerst braucht es einen Administrator mit Passwort und SSH-Schlüssel",
		textDriftSSHStays:      "SSH ist gehärtet und bleibt es, obwohl im Profil harden: false steht",
		textDriftSSHPort:       "SSH-Port %s",
		textDriftSSHWaits:      "SSH wartet auf eine neue Anmeldung über Port %s, die ihn bestätigt",
		textDriftSSHUnfinished: "Die Änderung des SSH-Ports wurde nicht abgeschlossen. Der Host nimmt sie um %s zurück, unter Host > Änderungen geht das früher",
		textDriftSSHHardenHand: "SSH lässt sich jetzt nicht härten: %s",
		textDriftSSHPortHand:   "Der SSH-Port lässt sich jetzt nicht ändern: %s",
		textDriftSSHOldPort:    "Der alte Port bleibt in der Firewall offen. Schließe ihn danach unter Sicherheit > Firewall und beim Anbieter.",
	}
}
