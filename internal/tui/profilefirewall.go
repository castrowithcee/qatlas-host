package tui

import (
	"slices"
	"strings"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
)

// The building block firewall of a profile: its differences and notes in words, and what a person must know before a step
// turns the firewall on or closes a port.

var firewallDriftTexts = map[string]kittui.TextID{
	profile.FirewallForeign: textDriftFwForeign, profile.FirewallMissing: textDriftFwMissing, profile.FirewallNoReason: textDriftFwNoReason,
	profile.FirewallExtra: textDriftFwExtra, profile.FirewallExtraByHand: textDriftFwExtraHand, profile.FirewallSSHShut: textDriftFwSSHShut,
	profile.FirewallByHand: textDriftFwHand, profile.FirewallKept: textDriftFwKept, profile.FirewallSSHOpens: textDriftFwSSHOpens,
	profile.FirewallScoped: textDriftFwScoped, profile.FirewallZones: textDriftFwZones, profile.FirewallPublished: textDriftFwPublished,
}

// firewallDrift translates the comparison of the firewall into its differences and its notes. The reason why an action
// refuses the host is shown as the action gives it; what is known of a port to close stands in the question.
func (m *Model) firewallDrift(message string) (differs, notes string) {
	var out, extra []string
	for _, p := range strings.Split(message, "; ") {
		if p == string(profile.StatusFits) {
			continue
		}
		text := kittui.Escape(p)
		if p == profile.FirewallOff {
			text = m.text.Lookup(textDriftFwOff)
		} else if ports, ok := strings.CutPrefix(p, profile.FirewallContainers); ok {
			text = m.text.Lookup(textDriftFwContainers) + kittui.Escape(ports)
		}
		for prefix, id := range firewallDriftTexts {
			if value, ok := strings.CutPrefix(p, prefix); ok {
				if prefix == profile.FirewallExtra || prefix == profile.FirewallMissing {
					value, _, _ = strings.Cut(value, " (")
				}
				text = m.text.Lookup(id, kittui.Escape(value))
			}
		}
		if slices.ContainsFunc(profile.FirewallNotes, func(prefix string) bool { return strings.HasPrefix(p, prefix) }) {
			extra = append(extra, text+".")
		} else {
			out = append(out, text)
		}
	}
	return strings.Join(out, ". "), strings.Join(extra, " ")
}

// firewallStep adds to the question of a step of the firewall what a person must know first.
func (m *Model) firewallStep(step control.ProfileStep, a *hostAsk) {
	t := m.text
	line := func(style kittui.TextStyle, id kittui.TextID, args ...any) {
		a.lead = append(a.lead, kittui.DialogLine{Text: t.Lookup(id, args...), Style: style})
	}
	switch step.Action {
	case hostchange.ActionFirewallEnable:
		a.revertAfter = sshRevertAfter
		line(kittui.StyleText, textAskDriftFwOn)
		line(kittui.StyleWarn, textAskDriftFwRestart)
		line(kittui.StyleWarn, textAskFsFwBack, sshRevertAfter)
		a.doneBack = func(string) string { return t.Lookup(textFsFwDone, sshRevertAfter) }
	case hostchange.ActionFirewallClose:
		a.danger = true
		var use control.ProfilePort
		if step.Port != nil {
			use = *step.Port
		}
		reason, listening := t.Lookup(textDriftFwNone), t.Lookup(textDriftFwNoneSeen)
		if use.Reason != "" {
			reason = kittui.Escape(use.Reason)
		}
		if len(use.Listening) > 0 {
			listening = kittui.Escape(strings.Join(use.Listening, ", "))
		}
		line(kittui.StyleText, textAskDriftFwClose, step.Args[0], step.Args[1])
		line(kittui.StyleText, textAskDriftFwReason, reason)
		line(kittui.StyleText, textAskDriftFwListening, listening)
		if use.Docker {
			line(kittui.StyleWarn, textAskDriftFwDocker)
		}
	}
}

const (
	textDriftFwOff          kittui.TextID = "drift.fw.off"
	textDriftFwForeign      kittui.TextID = "drift.fw.foreign"
	textDriftFwMissing      kittui.TextID = "drift.fw.missing"
	textDriftFwNoReason     kittui.TextID = "drift.fw.noreason"
	textDriftFwContainers   kittui.TextID = "drift.fw.containers"
	textDriftFwExtra        kittui.TextID = "drift.fw.extra"
	textDriftFwExtraHand    kittui.TextID = "drift.fw.extrahand"
	textDriftFwSSHShut      kittui.TextID = "drift.fw.sshshut"
	textDriftFwHand         kittui.TextID = "drift.fw.hand"
	textDriftFwKept         kittui.TextID = "drift.fw.kept"
	textDriftFwSSHOpens     kittui.TextID = "drift.fw.sshopens"
	textDriftFwScoped       kittui.TextID = "drift.fw.scoped"
	textDriftFwZones        kittui.TextID = "drift.fw.zones"
	textDriftFwPublished    kittui.TextID = "drift.fw.published"
	textDriftFwNone         kittui.TextID = "drift.fw.none"
	textDriftFwNoneSeen     kittui.TextID = "drift.fw.noneseen"
	textAskDriftFwOn        kittui.TextID = "ask.drift.fw.on"
	textAskDriftFwRestart   kittui.TextID = "ask.drift.fw.restart"
	textAskDriftFwClose     kittui.TextID = "ask.drift.fw.close"
	textAskDriftFwReason    kittui.TextID = "ask.drift.fw.reason"
	textAskDriftFwListening kittui.TextID = "ask.drift.fw.listening"
	textAskDriftFwDocker    kittui.TextID = "ask.drift.fw.docker"
)

func profileFirewallEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textDriftFwOff:          "the firewall is off",
		textDriftFwForeign:      "another firewall leads this host, %s",
		textDriftFwMissing:      "Port %s is closed, the profile wants it open",
		textDriftFwNoReason:     "Port %s is open without a reason",
		textDriftFwContainers:   "The firewall does not decide for the ports of containers",
		textDriftFwExtra:        "Port %s is open, but not in the profile",
		textDriftFwExtraHand:    "Open, but not in the profile, to close by hand: %s",
		textDriftFwSSHShut:      "The firewall restricts port %s of SSH, the profile wants it open for everyone",
		textDriftFwHand:         "To settle in the firewall by hand: %s",
		textDriftFwKept:         "Stays open although the profile does not name it: %s",
		textDriftFwSSHOpens:     "The building block ssh opens port %s",
		textDriftFwScoped:       "Open for some senders only: %s",
		textDriftFwZones:        "Zones of firewalld that are not compared: %s",
		textDriftFwPublished:    "Closed, although Docker publishes it for a container: %s",
		textDriftFwNone:         "none",
		textDriftFwNoneSeen:     "nothing seen",
		textAskDriftFwOn:        "The port of SSH is opened first, every other incoming connection is blocked. The ports of the profile open with the next changes, once this one is confirmed.",
		textAskDriftFwRestart:   "Where firewalld is turned on, a running Docker restarts and its containers stop for a moment.",
		textAskDriftFwClose:     "Port %s (%s) can no longer be reached from outside.",
		textAskDriftFwReason:    "Reason in the firewall: %s",
		textAskDriftFwListening: "Listening on it: %s",
		textAskDriftFwDocker:    "Docker publishes this port for a container.",
	}
}

func profileFirewallGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textDriftFwOff:          "die Firewall ist aus",
		textDriftFwForeign:      "eine andere Firewall führt diesen Host, %s",
		textDriftFwMissing:      "Port %s ist zu, das Profil will ihn offen",
		textDriftFwNoReason:     "Port %s ist ohne Begründung offen",
		textDriftFwContainers:   "Die Firewall entscheidet nicht über die Ports von Containern",
		textDriftFwExtra:        "Port %s ist offen, aber nicht im Profil",
		textDriftFwExtraHand:    "Offen, aber nicht im Profil, von Hand zu schließen: %s",
		textDriftFwSSHShut:      "Die Firewall schränkt Port %s von SSH ein, das Profil will ihn für alle offen",
		textDriftFwHand:         "Von Hand in der Firewall zu klären: %s",
		textDriftFwKept:         "Bleibt offen, obwohl das Profil es nicht nennt: %s",
		textDriftFwSSHOpens:     "Port %s öffnet der Baustein ssh",
		textDriftFwScoped:       "Nur für bestimmte Absender offen: %s",
		textDriftFwZones:        "Nicht verglichene Zonen von firewalld: %s",
		textDriftFwPublished:    "Zu, obwohl Docker ihn für einen Container veröffentlicht: %s",
		textDriftFwNone:         "keine",
		textDriftFwNoneSeen:     "nichts gesehen",
		textAskDriftFwOn:        "Der Port von SSH wird zuerst geöffnet, jede andere eingehende Verbindung wird blockiert. Die Ports des Profils öffnen die nächsten Änderungen, sobald diese bestätigt ist.",
		textAskDriftFwRestart:   "Wird firewalld eingeschaltet, startet ein laufendes Docker neu, und seine Container stoppen kurz.",
		textAskDriftFwClose:     "Port %s (%s) ist danach von außen nicht mehr erreichbar.",
		textAskDriftFwReason:    "Begründung in der Firewall: %s",
		textAskDriftFwListening: "Darauf lauscht: %s",
		textAskDriftFwDocker:    "Docker veröffentlicht diesen Port für einen Container.",
	}
}
