package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the members of the own WireGuard network: the hub that invites and takes answers, and the host that joins.
const (
	textKeyVPNInvite       kittui.TextID = "key.vpninvite"
	textKeyVPNAccept       kittui.TextID = "key.vpnaccept"
	textKeyVPNMemberRemove kittui.TextID = "key.vpnmemberremove"
	textKeyVPNJoin         kittui.TextID = "key.vpnjoin"
	textKeyVPNCopyInvite   kittui.TextID = "key.vpncopyinvite"
	textKeyVPNCopyAnswer   kittui.TextID = "key.vpncopyanswer"
	textVPNMembers         kittui.TextID = "vpn.members"
	textVPNMembersCount    kittui.TextID = "vpn.members.count"
	textVPNMembersNone     kittui.TextID = "vpn.members.none"
	textVPNMemberRow       kittui.TextID = "vpn.member.row"
	textVPNInviteRow       kittui.TextID = "vpn.invite.row"
	textVPNInviteExpired   kittui.TextID = "vpn.invite.expired"
	textVPNContactNA       kittui.TextID = "vpn.contact.na"
	textVPNContactNever    kittui.TextID = "vpn.contact.never"
	textVPNNeedsRoot       kittui.TextID = "vpn.needsroot"
	textVPNPickMember      kittui.TextID = "vpn.pick.member"
	textVPNPickInvite      kittui.TextID = "vpn.pick.invite"
	textTitleVPNInvite     kittui.TextID = "title.vpninvite"
	textLeadVPNInvite      kittui.TextID = "lead.vpninvite"
	textFieldVPNName       kittui.TextID = "field.vpnname"
	textHintVPNName        kittui.TextID = "hint.vpnname"
	textAskVPNInvite       kittui.TextID = "ask.vpninvite"
	textTitleVPNAccept     kittui.TextID = "title.vpnaccept"
	textLeadVPNAccept      kittui.TextID = "lead.vpnaccept"
	textFieldVPNAnswer     kittui.TextID = "field.vpnanswer"
	textHintVPNAnswer      kittui.TextID = "hint.vpnanswer"
	textAskVPNAccept       kittui.TextID = "ask.vpnaccept"
	textAskVPNAcceptOpen   kittui.TextID = "ask.vpnacceptopen"
	textTitleVPNRemove     kittui.TextID = "title.vpnmemberremove"
	textFieldVPNRemove     kittui.TextID = "field.vpnmemberremove"
	textAskVPNMemberRemove kittui.TextID = "ask.vpnmemberremove"
	textTitleVPNCopy       kittui.TextID = "title.vpncopy"
	textFieldVPNCopy       kittui.TextID = "field.vpncopy"
	textVPNMember          kittui.TextID = "vpn.member"
	textVPNMemberRunning   kittui.TextID = "vpn.member.running"
	textVPNMemberDown      kittui.TextID = "vpn.member.down"
	textVPNHubName         kittui.TextID = "vpn.hubname"
	textVPNOwnAddress      kittui.TextID = "vpn.ownaddress"
	textVPNAnswerLead      kittui.TextID = "vpn.answerlead"
	textVPNLeave           kittui.TextID = "vpn.leave"
	textTitleVPNJoin       kittui.TextID = "title.vpnjoin"
	textLeadVPNJoin        kittui.TextID = "lead.vpnjoin"
	textFieldVPNInvitation kittui.TextID = "field.vpninvitation"
	textHintVPNInvitation  kittui.TextID = "hint.vpninvitation"
	textAskVPNJoin         kittui.TextID = "ask.vpnjoin"
	textAskVPNJoinWG       kittui.TextID = "ask.vpnjoinwg"
)

var vpnMemberTexts = map[kittui.TextID][2]string{
	textKeyVPNInvite:       {"invite host", "Host einladen"},
	textKeyVPNAccept:       {"paste answer", "Antwort einfügen"},
	textKeyVPNMemberRemove: {"remove member", "Teilnehmer entfernen"},
	textKeyVPNJoin:         {"join hub", "Zentrale beitreten"},
	textKeyVPNCopyInvite:   {"copy invitation", "Einladung kopieren"},
	textKeyVPNCopyAnswer:   {"copy answer", "Antwort kopieren"},
	textVPNMembers:         {"Members", "Teilnehmer"},
	textVPNMembersCount:    {"%d members, %d open invitations", "%d Teilnehmer, %d offene Einladungen"},
	textVPNMembersNone: {
		"No host has joined yet. To bring a host in: invite it here, copy the invitation to the new host and join the hub there, then paste its answer here. " +
			"The hosts that joined reach each other through this host.",
		"Noch ist kein Host beigetreten. So holst du einen Host dazu: hier einladen, die Einladung auf den neuen Host kopieren und dort der Zentrale beitreten, " +
			"dann seine Antwort hier einfügen. Die beigetretenen Hosts erreichen einander über diesen Host.",
	},
	textVPNMemberRow:     {"%s  %s  joined %s, last contact: %s", "%s  %s  beigetreten %s, letzter Kontakt: %s"},
	textVPNInviteRow:     {"%s  %s  invitation open until %s, copy it to the new host:", "%s  %s  Einladung offen bis %s, kopiere sie auf den neuen Host:"},
	textVPNInviteExpired: {"%s  %s  invitation expired, remove it and invite again", "%s  %s  Einladung abgelaufen, entferne sie und lade neu ein"},
	textVPNContactNA:     {"not available", "nicht verfügbar"},
	textVPNContactNever:  {"never", "noch nie"},
	textVPNNeedsRoot: {
		"The last contact is only visible to root. Start Qatlas Host with sudo to see it.",
		"Den letzten Kontakt sieht nur root. Starte Qatlas Host mit sudo, dann wird er angezeigt.",
	},
	textVPNPickMember:  {"%s (member, %s)", "%s (Teilnehmer, %s)"},
	textVPNPickInvite:  {"%s (invitation, %s)", "%s (Einladung, %s)"},
	textTitleVPNInvite: {"Invite a host", "Host einladen"},
	textLeadVPNInvite: {
		"Gives the new host the next free address of the network and makes an invitation that is valid for 24 hours and works once. " +
			"It holds the address, the public key of the hub and its DNS name with the port, and no private key. Nothing is sent: you copy the text to the new host yourself.",
		"Gibt dem neuen Host die nächste freie Adresse des Netzes und erzeugt eine Einladung, die 24 Stunden gilt und nur einmal funktioniert. " +
			"Sie enthält die Adresse, den öffentlichen Schlüssel der Zentrale und ihren DNS-Namen mit Port, aber keinen privaten Schlüssel. Es wird nichts gesendet: du kopierst den Text selbst auf den neuen Host.",
	},
	textFieldVPNName: {"Name of the new host", "Name des neuen Hosts"},
	textHintVPNName: {
		"1 to 32 lowercase letters, digits and dashes, such as web-1.",
		"1 bis 32 Kleinbuchstaben, Ziffern und Bindestriche, zum Beispiel web-1.",
	},
	textAskVPNInvite: {
		"Invite the new host %s: reserve its address in the VPN network and record a single-use invitation that is valid for 24 hours.",
		"Den neuen Host %s einladen: seine Adresse im VPN-Netz reservieren und eine Einladung festhalten, die einmal gilt und 24 Stunden gültig ist.",
	},
	textTitleVPNAccept: {"Paste the answer of a host", "Antwort eines Hosts einfügen"},
	textLeadVPNAccept: {
		"Paste the answer that the new host showed after it joined. It holds the public key of the new host and the number of the invitation, and no private key. " +
			"Then you see the commands, and only after your confirmation the host is added as a member.",
		"Füge die Antwort ein, die der neue Host nach dem Beitritt angezeigt hat. Sie enthält den öffentlichen Schlüssel des neuen Hosts und die Nummer der Einladung, aber keinen privaten Schlüssel. " +
			"Danach siehst du die Befehle, und erst nach deiner Bestätigung wird der Host als Teilnehmer eingetragen.",
	},
	textFieldVPNAnswer: {"Answer of the new host", "Antwort des neuen Hosts"},
	textHintVPNAnswer: {
		"The whole text, it starts with qhost-vpn-answer-v1:",
		"Der ganze Text, er beginnt mit qhost-vpn-answer-v1:",
	},
	textAskVPNAccept: {
		"Let the host %s (address %s) in: add it with its public key as a peer to the interface qhost0 and to the configuration, and record it as a member. It can then reach the hub and the other members.",
		"Den Host %s (Adresse %s) hereinlassen: ihn mit seinem öffentlichen Schlüssel als Gegenstelle zur Schnittstelle qhost0 und zur Konfiguration hinzufügen und als Teilnehmer festhalten. Er erreicht dann die Zentrale und die anderen Teilnehmer.",
	},
	textAskVPNAcceptOpen: {
		"Let the host with this answer in: add it with its public key as a peer to the interface qhost0 and record it as a member. If no open invitation belongs to the answer, the change is refused.",
		"Den Host mit dieser Antwort hereinlassen: ihn mit seinem öffentlichen Schlüssel als Gegenstelle zur Schnittstelle qhost0 hinzufügen und als Teilnehmer festhalten. Gehört keine offene Einladung zur Antwort, wird die Änderung abgelehnt.",
	},
	textTitleVPNRemove: {"Remove a member or an invitation", "Teilnehmer oder Einladung entfernen"},
	textFieldVPNRemove: {"Member or invitation", "Teilnehmer oder Einladung"},
	textAskVPNMemberRemove: {
		"Remove %s from the VPN: take it off the interface qhost0 and out of the configuration and the list, so it can no longer reach the hub or the other members. An open invitation is withdrawn, so its answer is refused. The configuration on the removed host stays.",
		"%s aus dem VPN entfernen: von der Schnittstelle qhost0, aus der Konfiguration und aus der Liste nehmen, sodass er die Zentrale und die anderen Teilnehmer nicht mehr erreicht. Eine offene Einladung wird zurückgezogen, ihre Antwort wird dann abgelehnt. Die Konfiguration auf dem entfernten Host bleibt.",
	},
	textTitleVPNCopy: {"Copy an invitation", "Einladung kopieren"},
	textFieldVPNCopy: {"Invitation", "Einladung"},
	textVPNMember:    {"Member of a WireGuard network", "Teilnehmer eines WireGuard-Netzes"},
	textVPNMemberRunning: {
		"This host joined the hub below and reaches the other members through it.",
		"Dieser Host ist der unten genannten Zentrale beigetreten und erreicht die anderen Teilnehmer über sie.",
	},
	textVPNMemberDown: {
		"This host joined the hub below, but its interface is not up, so it does not reach the network. If the hub has not taken the answer yet, this is why: send it the answer below. An admin can look at the service with:\n" +
			"sudo systemctl status wg-quick@qhost0",
		"Dieser Host ist der unten genannten Zentrale beigetreten, aber seine Schnittstelle ist nicht oben, er erreicht das Netz also nicht. Hat die Zentrale die Antwort noch nicht übernommen, liegt es daran: schicke ihr die Antwort unten. Ein Admin sieht den Dienst so an:\n" +
			"sudo systemctl status wg-quick@qhost0",
	},
	textVPNHubName:    {"Hub", "Zentrale"},
	textVPNOwnAddress: {"Address of this host", "Adresse dieses Hosts"},
	textVPNAnswerLead: {
		"Answer for the hub, copy it and paste it there (it holds only the public key of this host):",
		"Antwort für die Zentrale, kopiere sie und füge sie dort ein (sie enthält nur den öffentlichen Schlüssel dieses Hosts):",
	},
	textVPNLeave: {
		"To leave the network, take the join back in the list of changes (Host, Changes, undo) or with sudo qhost host undo. Remove the host on the hub as well.",
		"Um das Netz zu verlassen, nimm den Beitritt in der Liste der Änderungen zurück (Host, Änderungen, Rückgängig) oder mit sudo qhost host undo. Entferne den Host auch auf der Zentrale.",
	},
	textTitleVPNJoin: {"Join a hub", "Einer Zentrale beitreten"},
	textLeadVPNJoin: {
		"Paste the invitation from the hub. This host makes its own private key, which stays in /etc/wireguard/qhost0.conf (root only, never shown, never sent), " +
			"and sets up the interface qhost0 with the hub as its only peer. Then it shows an answer with its public key, which you paste on the hub. Before anything runs, you see every command and confirm it.",
		"Füge die Einladung von der Zentrale ein. Dieser Host erzeugt seinen eigenen privaten Schlüssel, der in /etc/wireguard/qhost0.conf bleibt (nur für root, nie angezeigt, nie gesendet), " +
			"und richtet die Schnittstelle qhost0 mit der Zentrale als einziger Gegenstelle ein. Danach zeigt er eine Antwort mit seinem öffentlichen Schlüssel, die du auf der Zentrale einfügst. Bevor etwas läuft, siehst du jeden Befehl und bestätigst ihn.",
	},
	textFieldVPNInvitation: {"Invitation", "Einladung"},
	textHintVPNInvitation: {
		"The whole text, it starts with qhost-vpn-invitation-v1: and is valid for 24 hours.",
		"Der ganze Text, er beginnt mit qhost-vpn-invitation-v1: und gilt 24 Stunden.",
	},
	textAskVPNJoin: {
		"Join the WireGuard network of the hub %s as %s: make the key of this host, write the interface qhost0 with the hub as its only peer and start it now and at every boot. The key stays on this host.",
		"Dem WireGuard-Netz der Zentrale %s als %s beitreten: den Schlüssel dieses Hosts erzeugen, die Schnittstelle qhost0 mit der Zentrale als einziger Gegenstelle schreiben und sie jetzt und bei jedem Start starten. Der Schlüssel bleibt auf diesem Host.",
	},
	textAskVPNJoinWG: {
		"WireGuard is not installed. Install it (the package wireguard-tools), then join the WireGuard network of the hub %s as %s: make the key of this host, write the interface qhost0 with the hub as its only peer and start it now and at every boot. The key stays on this host.",
		"WireGuard ist nicht installiert. Es wird installiert (das Paket wireguard-tools), dann tritt dieser Host dem WireGuard-Netz der Zentrale %s als %s bei: den Schlüssel dieses Hosts erzeugen, die Schnittstelle qhost0 mit der Zentrale als einziger Gegenstelle schreiben und sie jetzt und bei jedem Start starten. Der Schlüssel bleibt auf diesem Host.",
	},
}

func vpnMemberEnglish() map[kittui.TextID]string { return pickTexts(vpnMemberTexts, 0) }

func vpnMemberGerman() map[kittui.TextID]string { return pickTexts(vpnMemberTexts, 1) }
