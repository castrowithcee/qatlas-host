package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of Permissions of a control station and of the choice Own server in the invitation. Every group of
// stationperms has a sentence of what it allows, under permGroupText.
const (
	textKeyPermissions kittui.TextID = "key.stationperms"
	textKeyPermOn      kittui.TextID = "key.stationpermon"
	textKeyPermOff     kittui.TextID = "key.stationpermoff"

	textColPermGroup kittui.TextID = "col.permgroup"
	textColPermUntil kittui.TextID = "col.permuntil"

	textPermEmpty      kittui.TextID = "stationperm.empty"
	textPermTitle      kittui.TextID = "stationperm.title"
	textPermOn         kittui.TextID = "stationperm.on"
	textPermOff        kittui.TextID = "stationperm.off"
	textPermExpired    kittui.TextID = "stationperm.expired"
	textPermKeyChanged kittui.TextID = "stationperm.keychanged"
	textPermNotCoupled kittui.TextID = "stationperm.notcoupled"
	textPermInvited    kittui.TextID = "stationperm.invited"
	textPermNever      kittui.TextID = "stationperm.never"
	textPermNoEnd      kittui.TextID = "stationperm.noend"
	textPermAccess     kittui.TextID = "stationperm.access"
	textPermAccessWhy  kittui.TextID = "stationperm.accesswhy"
	textPermRoleRead   kittui.TextID = "stationperm.roleread"
	textPermUnreadable kittui.TextID = "stationperm.unreadable"

	textRunsTitle      kittui.TextID = "stationperm.runs"
	textRunsNone       kittui.TextID = "stationperm.runsnone"
	textRunsUnreadable kittui.TextID = "stationperm.runsunreadable"
	textRunDone        kittui.TextID = "stationperm.rundone"
	textRunFailed      kittui.TextID = "stationperm.runfailed"
	textRunRestored    kittui.TextID = "stationperm.runrestored"
	textRunUnclear     kittui.TextID = "stationperm.rununclear"

	textTitleStationPerm   kittui.TextID = "title.stationperm"
	textLeadStationPerm    kittui.TextID = "lead.stationperm"
	textFieldPermKey       kittui.TextID = "field.permkey"
	textHintPermKey        kittui.TextID = "hint.permkey"
	textFieldPermExpires   kittui.TextID = "field.permexpires"
	textHintPermExpires    kittui.TextID = "hint.permexpires"
	textProblemPermKey     kittui.TextID = "problem.permkey"
	textProblemPermExpires kittui.TextID = "problem.permexpires"
	textAskPermOn          kittui.TextID = "ask.stationpermon"
	textWhatPermOn         kittui.TextID = "what.stationpermon"
	textAskPermOff         kittui.TextID = "ask.stationpermoff"
	textWhatPermOff        kittui.TextID = "what.stationpermoff"

	textFieldStationApprove kittui.TextID = "field.stationapprove"
	textHintStationApprove  kittui.TextID = "hint.stationapprove"
	textApproveEvery        kittui.TextID = "stations.approveevery"
	textApproveOwn          kittui.TextID = "stations.approveown"
	textProblemOwnServer    kittui.TextID = "problem.ownserver"
	textWhatOwnServer       kittui.TextID = "what.ownserver"

	textStationAllStacks       kittui.TextID = "stationperm.stationallstacks"
	textStationAllStacksOf     kittui.TextID = "stationperm.stationallstacksof"
	textStationOfferWhy        kittui.TextID = "stationperm.stationofferwhy"
	textStationAllWhy          kittui.TextID = "stationperm.stationallwhy"
	textStationGrantWhy        kittui.TextID = "stationperm.stationgrantwhy"
	textStationGrantsUnread    kittui.TextID = "stationperm.stationgrantsunread"
	textStationEngineUnread    kittui.TextID = "stationperm.stationengineunread"
	textStationEngineLogUnread kittui.TextID = "stationperm.stationenginelogunread"
	textTitleStationAll        kittui.TextID = "title.stationall"
	textLeadStationAll         kittui.TextID = "stationperm.leadstationall"
	textAskStationAll          kittui.TextID = "stationperm.askstationall"
	textWhatStationAll         kittui.TextID = "stationperm.whatstationall"
	textGrantStackGone         kittui.TextID = "stationperm.grantstackgone"
)

func stationPermsEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyPermissions: "permissions", textKeyPermOn: "turn on", textKeyPermOff: "turn off",
		textColPermGroup: "permission", textColPermUntil: "until",
		textPermEmpty: "No permission.",
		textPermTitle: "Permissions of the control station %s", textPermOn: "on", textPermOff: "off", textPermExpired: "expired",
		textPermKeyChanged: "key changed", textPermNotCoupled: "not coupled", textPermInvited: "invited", textPermNever: "never",
		textPermNoEnd: "no end", textPermAccess: "Access",
		textPermAccessWhy: "Access cannot be allowed: admins, users, SSH keys and settings, the firewall, the VPN, secrets and control stations " +
			"always need an approval, because whoever may grant access can give itself every other right.",
		textPermRoleRead: "This control station has the role read and only looks, so nothing can be turned on. To change that, remove it and " +
			"invite it again with the role propose.",
		textPermUnreadable:        "The permissions cannot be read: %s",
		permGroupText("services"): "Restart services, except those for access and protection, such as SSH.",
		permGroupText("updates"):  "Install updates as root. Never a restart of the host. Automatic updates stay a proposal.",
		permGroupText("recipes"):  "Install and set up software from a fixed list, as root. Never with a secret, and no port is opened.",
		permGroupText("profiles"): "Assign a profile and, as root, match updates, recipes and areas to it without an approval, also with recipes off. Never admins, SSH or the firewall.",
		permGroupText("stacks"):   "Restart all stacks of the system engine and update them within their rule, also later ones. Rootless stacks: an admin with sudo allows them on their instance.",
		textRunsTitle:             "Run without an approval", textRunsNone: "Nothing yet.", textRunsUnreadable: "The action log cannot be read: %s",
		textRunDone: "done", textRunFailed: "failed", textRunRestored: "restored", textRunUnclear: "unclear",
		textTitleStationPerm: "Turn on a permission",
		textLeadStationPerm: "The control station may then run the actions of this group on this host without an approval. Nothing happens until " +
			"you confirm with sudo.",
		textFieldPermKey: "Fingerprint of the station key",
		textHintPermKey: "Read it on the control station itself: station_key in the output of 'qhost control allowed'. " +
			"Do not take it from this host, whose stored key could have been swapped.",
		textFieldPermExpires: "Last day", textHintPermExpires: "YYYY-MM-DD in UTC. Empty: it holds until you turn it off.",
		textProblemPermKey:      "Enter the fingerprint as the control station shows it, starting with SHA256:.",
		textProblemPermExpires:  "Enter a day of today or later as YYYY-MM-DD, or leave it empty.",
		textAskPermOn:           "Allow the control station %s to run the group %s without an approval?",
		textWhatPermOn:          "It holds for the key with the fingerprint you entered. Whoever takes over this control station can then do this on this host.",
		textAskPermOff:          "Turn off the group %s for the control station %s?",
		textWhatPermOff:         "Its next order needs an approval again. An action that already runs ends as usual.",
		textFieldStationApprove: "Approval",
		textHintStationApprove:  "Only with the role propose. Own server turns on every permission, for a server you own yourself.",
		textApproveEvery:        "Approve every change", textApproveOwn: "Own server",
		textProblemOwnServer:       "Own server needs the role propose.",
		textWhatOwnServer:          "Whoever takes over this control station can do everything listed below on this host.",
		textStationAllStacks:       "all stacks",
		textStationAllStacksOf:     "all stacks of %s",
		textStationOfferWhy:        "Turn on to let this control station run every action on every stack of %s, also later ones, without an approval. Only an admin with sudo on this host allows this.",
		textStationAllWhy:          "Every action on every stack of %s, also later ones, without an approval.",
		textStationGrantWhy:        "%s on the stack %s of %s without an approval.",
		textStationGrantsUnread:    "The grants of this control station cannot be read: %s",
		textStationEngineUnread:    "%s was not asked: %s. Its grants and runs are not shown.",
		textStationEngineLogUnread: "The action log of %s cannot be read: %s",
		textTitleStationAll:        "Allow all stacks",
		textLeadStationAll:         "The control station may then run every action on every stack of this engine without an approval, also on later ones. Nothing happens until you confirm with sudo.",
		textAskStationAll:          "Allow the control station %s every action on all stacks of %s?",
		textWhatStationAll:         "It holds for the key with the fingerprint you entered. Whoever takes over this control station can then do this on all stacks of this engine.",
		textGrantStackGone:         "stack gone",
	}
}

func stationPermsGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyPermissions: "Berechtigungen", textKeyPermOn: "einschalten", textKeyPermOff: "ausschalten",
		textColPermGroup: "Berechtigung", textColPermUntil: "bis",
		textPermEmpty: "Keine Berechtigung.",
		textPermTitle: "Berechtigungen der Leitstelle %s", textPermOn: "an", textPermOff: "aus", textPermExpired: "abgelaufen",
		textPermKeyChanged: "Schlüssel getauscht", textPermNotCoupled: "nicht gekoppelt", textPermInvited: "eingeladen", textPermNever: "nie",
		textPermNoEnd: "ohne Ende", textPermAccess: "Zugang",
		textPermAccessWhy: "Zugang lässt sich nicht erlauben: Admins, Benutzer, SSH-Schlüssel und -Einstellungen, Firewall, VPN, Secrets und " +
			"Leitstellen brauchen immer eine Freigabe, denn wer Zugang vergeben darf, kann sich jedes andere Recht selbst holen.",
		textPermRoleRead: "Diese Leitstelle hat die Rolle lesen und schaut nur zu, deshalb lässt sich nichts einschalten. Zum Ändern " +
			"entferne sie und lade sie mit der Rolle anfragen neu ein.",
		textPermUnreadable:        "Die Berechtigungen lassen sich nicht lesen: %s",
		permGroupText("services"): "Dienste neu starten, außer denen für Zugang und Schutz, etwa SSH.",
		permGroupText("updates"):  "Updates mit root-Rechten einspielen. Nie ein Neustart des Hosts. Automatische Updates bleiben ein Vorschlag.",
		permGroupText("recipes"):  "Software aus einer festen Liste mit root-Rechten installieren und einstellen. Nie mit einem Geheimnis, kein Port wird geöffnet.",
		permGroupText("profiles"): "Ein Profil zuweisen und Updates, Rezepte und Bereiche mit root-Rechten ohne Freigabe daran angleichen, auch wenn recipes aus ist. Nie Admins, SSH oder Firewall.",
		permGroupText("stacks"):   "Alle Stacks der System-Engine neu starten und nach ihrer Regel aktualisieren, auch spätere. Rootless Stacks erlaubt ein Admin mit sudo auf ihrer Instanz.",
		textRunsTitle:             "Ohne Freigabe ausgeführt", textRunsNone: "Noch nichts.", textRunsUnreadable: "Das Protokoll lässt sich nicht lesen: %s",
		textRunDone: "erledigt", textRunFailed: "gescheitert", textRunRestored: "zurückgesetzt", textRunUnclear: "unklar",
		textTitleStationPerm: "Berechtigung einschalten",
		textLeadStationPerm: "Die Leitstelle darf dann die Aktionen dieser Gruppe auf diesem Host ohne Freigabe ausführen. Erst nach deiner " +
			"Bestätigung mit sudo passiert etwas.",
		textFieldPermKey: "Fingerabdruck des Station-Schlüssels",
		textHintPermKey: "Lies ihn auf der Leitstelle selbst ab: station_key in der Ausgabe von 'qhost control allowed'. " +
			"Nimm ihn nicht von diesem Host, dessen hinterlegter Schlüssel getauscht sein könnte.",
		textFieldPermExpires: "Letzter Tag", textHintPermExpires: "JJJJ-MM-TT in UTC. Leer: gilt, bis du sie ausschaltest.",
		textProblemPermKey:      "Gib den Fingerabdruck so ein, wie ihn die Leitstelle zeigt, beginnend mit SHA256:.",
		textProblemPermExpires:  "Gib einen Tag ab heute als JJJJ-MM-TT ein oder lass das Feld leer.",
		textAskPermOn:           "Soll die Leitstelle %s die Gruppe %s ohne Freigabe ausführen dürfen?",
		textWhatPermOn:          "Sie gilt für den Schlüssel mit dem eingegebenen Fingerabdruck. Wer diese Leitstelle übernimmt, kann das dann auf diesem Host tun.",
		textAskPermOff:          "Die Gruppe %s für die Leitstelle %s ausschalten?",
		textWhatPermOff:         "Ihr nächster Auftrag braucht wieder eine Freigabe. Eine laufende Aktion endet wie gewohnt.",
		textFieldStationApprove: "Freigabe",
		textHintStationApprove:  "Nur mit der Rolle anfragen. Eigener Server schaltet alle Berechtigungen ein, für einen Server, der dir selbst gehört.",
		textApproveEvery:        "Jede Änderung freigeben", textApproveOwn: "Eigener Server",
		textProblemOwnServer:       "Eigener Server braucht die Rolle anfragen.",
		textWhatOwnServer:          "Wer diese Leitstelle übernimmt, kann alles unten Aufgeführte auf diesem Host tun.",
		textStationAllStacks:       "alle Stacks",
		textStationAllStacksOf:     "alle Stacks von %s",
		textStationOfferWhy:        "Einschalten, damit diese Leitstelle alle Aktionen an allen Stacks von %s, auch späteren, ohne Freigabe ausführen darf. Das erlaubt nur ein Admin mit sudo auf diesem Host.",
		textStationAllWhy:          "Alle Aktionen an allen Stacks von %s, auch späteren, ohne Freigabe.",
		textStationGrantWhy:        "%s am Stack %s von %s ohne Freigabe.",
		textStationGrantsUnread:    "Die Freigaben dieser Leitstelle lassen sich nicht lesen: %s",
		textStationEngineUnread:    "%s wurde nicht gefragt: %s. Freigaben und Ausführungen dort fehlen.",
		textStationEngineLogUnread: "Das Protokoll von %s lässt sich nicht lesen: %s",
		textTitleStationAll:        "Alle Stacks erlauben",
		textLeadStationAll:         "Die Leitstelle darf dann alle Aktionen an allen Stacks dieser Engine, auch späteren, ohne Freigabe ausführen. Erst nach deiner Bestätigung mit sudo passiert etwas.",
		textAskStationAll:          "Die Leitstelle %s alle Aktionen an allen Stacks von %s erlauben?",
		textWhatStationAll:         "Sie gilt für den Schlüssel mit dem eingegebenen Fingerabdruck. Wer diese Leitstelle übernimmt, kann das dann an allen Stacks dieser Engine tun.",
		textGrantStackGone:         "Stack fehlt",
	}
}
