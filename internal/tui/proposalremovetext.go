package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the proposal kinds notify-remove, host-notify-remove, grant-remove and credential-delete and hook-remove. Each warning
// starts with its label so it reads as a notice of its own.
const (
	textPropKindRmChannel     kittui.TextID = "prop.kind.rmchannel"
	textPropKindRmHostChannel kittui.TextID = "prop.kind.rmhostchannel"
	textPropKindRmGrant       kittui.TextID = "prop.kind.rmgrant"
	textPropKindRmCredential  kittui.TextID = "prop.kind.rmcredential"
	textPropKindRmHook        kittui.TextID = "prop.kind.rmhook"
	textPropActRmHookRef      kittui.TextID = "prop.act.hookref"
	textPropActRmHook         kittui.TextID = "prop.act.rmhook"
	textPropActNoHook         kittui.TextID = "prop.act.nohook"
	textPropWarnHook          kittui.TextID = "prop.warn.hook"
	textPropWarnHookLast      kittui.TextID = "prop.warn.hooklast"
	textAskPropRmHook         kittui.TextID = "ask.proprmhook"
	textDonePropRmHook        kittui.TextID = "done.proprmhook"
	textPropActGrant          kittui.TextID = "prop.act.grant"
	textPropActCredential     kittui.TextID = "prop.act.credential"
	textPropActRmChannel      kittui.TextID = "prop.act.rmchannel"
	textPropActRmGrant        kittui.TextID = "prop.act.rmgrant"
	textPropActRmCredential   kittui.TextID = "prop.act.rmcredential"
	textPropActNoGrant        kittui.TextID = "prop.act.nogrant"
	textPropActNoCredential   kittui.TextID = "prop.act.nocredential"
	textPropWarnNoChannel     kittui.TextID = "prop.warn.nochannel"
	textPropWarnLostEvents    kittui.TextID = "prop.warn.lostevents"
	textPropWarnFollowers     kittui.TextID = "prop.warn.followers"
	textPropWarnGrant         kittui.TextID = "prop.warn.grant"
	textPropWarnGitHub        kittui.TextID = "prop.warn.github"
	textPropWarnRegistry      kittui.TextID = "prop.warn.registry"
	textPropWarnRegistryNone  kittui.TextID = "prop.warn.registrynone"
	textPropWarnCredential    kittui.TextID = "prop.warn.credential"
	textPropWarnChannelCred   kittui.TextID = "prop.warn.channelcred"
	textAskPropRmChannel      kittui.TextID = "ask.proprmchannel"
	textAskPropRmGrant        kittui.TextID = "ask.proprmgrant"
	textAskPropRmCredential   kittui.TextID = "ask.proprmcredential"
	textDonePropRmChannel     kittui.TextID = "done.proprmchannel"
	textDonePropRmGrant       kittui.TextID = "done.proprmgrant"
	textDonePropRmCredential  kittui.TextID = "done.proprmcredential"
)

func proposalRemoveEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPropKindRmChannel:     "channel removal",
		textPropKindRmHostChannel: "host channel removal",
		textPropKindRmGrant:       "grant removal",
		textPropKindRmCredential:  "credential deletion",
		textPropKindRmHook:        "webhook removal",
		textPropActRmHookRef:      "webhook %s: stack %s, instance %s",
		textPropActRmHook: "The webhook %s of the stack %s is removed from the webhook receiver. Its secret address then gets 404 within ten seconds and cannot be brought back. " +
			"A person can add a new webhook.",
		textPropActNoHook:     "The webhook does not exist any more. The proposal cannot be approved. Reject it.",
		textPropWarnHookLast:  "WARNING: The stack %s has no other webhook. Afterwards a call can no longer make Qatlas Host check it at once or update it in automatic mode.",
		textPropWarnHook:      "WARNING: The secret address of this webhook stops working for the stack %s. Other webhooks of the stack that stay: %d.",
		textAskPropRmHook:     "Approve proposal %s and remove the webhook %s? Its secret address stops working and cannot be brought back.",
		textDonePropRmHook:    "The webhook %s is removed.",
		textPropActGrant:      "grant %s: user %s, action %s, stack %s",
		textPropActCredential: "credential: %s",
		textPropActRmChannel: "The channel %s (%s) is removed together with the credentials stored for it, such as an address or a token. They cannot be brought back. " +
			"It sent to: %s. A person can add the channel again.",
		textPropActRmGrant: "The grant %s is removed. User %s can no longer take the action %s for the stack %s without sudo. " +
			"A person can grant it again.",
		textPropActRmCredential: "The credential %s is deleted and cannot be brought back. Its value is not shown here. A person who knows the value can store it again.",
		textPropActNoGrant:      "The grant does not exist any more or is another grant than the one proposed. The proposal cannot be approved. Reject it.",
		textPropActNoCredential: "The credential does not exist any more. The proposal cannot be approved. Reject it.",
		textPropWarnNoChannel:   "WARNING: This is the last channel. Afterwards no notification of any event is sent at all.",
		textPropWarnLostEvents:  "WARNING: Afterwards these events reach no channel: %s.",
		textPropWarnFollowers:   "WARNING: Deploy services that follow the channels of the host send nothing through it any more.",
		textPropWarnGrant: "WARNING: Afterwards %s needs sudo for the action %s on the stack %s, in the terminal interface, on the command line and over MCP. " +
			"The same holds for every agent under this account.",
		textPropWarnGitHub:       "WARNING: Afterwards release notes are asked from GitHub without a token, which allows far fewer requests. The notes of every stack can fail to load.",
		textPropWarnRegistry:     "WARNING: Afterwards the registry is asked without a login. The stacks %s can no longer pull or check updates of their images from it if it is private.",
		textPropWarnRegistryNone: "WARNING: Afterwards the registry is asked without a login. No stack runs an image from it now.",
		textPropWarnCredential:   "WARNING: Afterwards whatever uses this credential by its name no longer finds it.",
		textPropWarnChannelCred:  "WARNING: This holds the address, token or key of the channel %s. Afterwards that channel can no longer send until a person enters it again.",
		textAskPropRmChannel:     "Approve proposal %s and remove the channel %s? Its stored credentials are deleted with it.",
		textAskPropRmGrant:       "Approve proposal %s and remove the grant %s?",
		textAskPropRmCredential:  "Approve proposal %s and delete the credential %s? It is lost.",
		textDonePropRmChannel:    "The channel %s is removed.",
		textDonePropRmGrant:      "The grant %s is removed.",
		textDonePropRmCredential: "The credential %s is deleted.",
	}
}

func proposalRemoveGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPropKindRmChannel:     "Kanal entfernen",
		textPropKindRmHostChannel: "Host-Kanal entfernen",
		textPropKindRmGrant:       "Freigabe entfernen",
		textPropKindRmCredential:  "Zugangsdaten löschen",
		textPropKindRmHook:        "Webhook entfernen",
		textPropActRmHookRef:      "Webhook %s: Stack %s, Instanz %s",
		textPropActRmHook: "Der Webhook %s des Stacks %s wird aus dem Webhook-Empfänger entfernt. Seine geheime Adresse liefert danach binnen zehn Sekunden 404 und lässt sich nicht zurückholen. " +
			"Ein Mensch kann einen neuen Webhook anlegen.",
		textPropActNoHook:     "Den Webhook gibt es nicht mehr. Der Vorschlag kann nicht freigegeben werden, lehne ihn ab.",
		textPropWarnHookLast:  "WARNUNG: Der Stack %s hat keinen weiteren Webhook. Danach kann ein Aufruf Qatlas Host nicht mehr dazu bringen, ihn sofort zu prüfen oder im automatischen Modus zu aktualisieren.",
		textPropWarnHook:      "WARNUNG: Die geheime Adresse dieses Webhooks funktioniert für den Stack %s danach nicht mehr. Weitere Webhooks des Stacks, die bleiben: %d.",
		textAskPropRmHook:     "Vorschlag %s freigeben und den Webhook %s entfernen? Seine geheime Adresse funktioniert danach nicht mehr und lässt sich nicht zurückholen.",
		textDonePropRmHook:    "Der Webhook %s ist entfernt.",
		textPropActGrant:      "Freigabe %s: Benutzer %s, Aktion %s, Stack %s",
		textPropActCredential: "Zugangsdaten: %s",
		textPropActRmChannel: "Der Kanal %s (%s) wird entfernt, zusammen mit den Zugangsdaten, die für ihn gespeichert sind, etwa einer Adresse oder einem Token. Sie lassen sich nicht zurückholen. " +
			"Er sendete an: %s. Ein Mensch kann den Kanal wieder anlegen.",
		textPropActRmGrant: "Die Freigabe %s wird entfernt. Benutzer %s darf die Aktion %s für den Stack %s danach nicht mehr ohne sudo ausführen. " +
			"Ein Mensch kann sie erneut erteilen.",
		textPropActRmCredential: "Die Zugangsdaten %s werden gelöscht und lassen sich nicht zurückholen. Der Wert wird hier nicht gezeigt. Wer den Wert kennt, kann sie wieder speichern.",
		textPropActNoGrant:      "Die Freigabe gibt es nicht mehr oder sie ist eine andere als die vorgeschlagene. Der Vorschlag kann nicht freigegeben werden, lehne ihn ab.",
		textPropActNoCredential: "Die Zugangsdaten gibt es nicht mehr. Der Vorschlag kann nicht freigegeben werden, lehne ihn ab.",
		textPropWarnNoChannel:   "WARNUNG: Das ist der letzte Kanal. Danach wird keine Benachrichtigung zu irgendeinem Ereignis mehr gesendet.",
		textPropWarnLostEvents:  "WARNUNG: Danach erreichen diese Ereignisse keinen Kanal mehr: %s.",
		textPropWarnFollowers:   "WARNUNG: Deploy-Dienste, die den Kanälen des Hosts folgen, senden danach nichts mehr darüber.",
		textPropWarnGrant: "WARNUNG: Danach braucht %s für die Aktion %s auf dem Stack %s wieder sudo, in der Terminal-Oberfläche, auf der Kommandozeile und über MCP. " +
			"Das gilt auch für jeden Agenten unter diesem Konto.",
		textPropWarnGitHub:       "WARNUNG: Danach werden Release-Notes ohne Token bei GitHub abgefragt, was weit weniger Anfragen erlaubt. Die Notes jedes Stacks können dann nicht mehr laden.",
		textPropWarnRegistry:     "WARNUNG: Danach wird die Registry ohne Anmeldung abgefragt. Die Stacks %s können Images von dort nicht mehr ziehen oder auf Updates prüfen, wenn sie privat ist.",
		textPropWarnRegistryNone: "WARNUNG: Danach wird die Registry ohne Anmeldung abgefragt. Aktuell nutzt kein Stack ein Image von dort.",
		textPropWarnCredential:   "WARNUNG: Danach finden Teile, die diese Zugangsdaten über ihren Namen nutzen, sie nicht mehr.",
		textPropWarnChannelCred:  "WARNUNG: Das ist die Adresse, das Token oder der Schlüssel des Kanals %s. Danach kann dieser Kanal nicht mehr senden, bis ein Mensch sie wieder einträgt.",
		textAskPropRmChannel:     "Vorschlag %s freigeben und den Kanal %s entfernen? Seine gespeicherten Zugangsdaten werden mit gelöscht.",
		textAskPropRmGrant:       "Vorschlag %s freigeben und die Freigabe %s entfernen?",
		textAskPropRmCredential:  "Vorschlag %s freigeben und die Zugangsdaten %s löschen? Sie sind danach weg.",
		textDonePropRmChannel:    "Der Kanal %s ist entfernt.",
		textDonePropRmGrant:      "Die Freigabe %s ist entfernt.",
		textDonePropRmCredential: "Die Zugangsdaten %s sind gelöscht.",
	}
}
