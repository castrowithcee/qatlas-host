package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

const (
	textKeyVault kittui.TextID = "key.vault"

	textVaultOpenMachine   kittui.TextID = "vault.open.machine"
	textVaultOpenStrict    kittui.TextID = "vault.open.strict"
	textVaultLocked        kittui.TextID = "vault.locked"
	textVaultPlain         kittui.TextID = "vault.plain"
	textVaultNone          kittui.TextID = "vault.none"
	textVaultUnreadable    kittui.TextID = "vault.unreadable"
	textVaultReasonStrict  kittui.TextID = "vault.reason.strict"
	textVaultReasonNoKey   kittui.TextID = "vault.reason.nokey"
	textVaultReasonWrong   kittui.TextID = "vault.reason.wrong"
	textVaultReasonFailed  kittui.TextID = "vault.reason.failed"
	textVaultWaiting       kittui.TextID = "vault.waiting"
	textVaultRenew         kittui.TextID = "vault.renew"
	textTitleVaultSetup    kittui.TextID = "title.vaultsetup"
	textTitleVaultUnlock   kittui.TextID = "title.vaultunlock"
	textTitleVaultChange   kittui.TextID = "title.vaultchange"
	textFieldVaultPass     kittui.TextID = "field.vaultpass"
	textFieldVaultRepeat   kittui.TextID = "field.vaultrepeat"
	textFieldVaultMode     kittui.TextID = "field.vaultmode"
	textFieldVaultKind     kittui.TextID = "field.vaultkind"
	textFieldVaultSecret   kittui.TextID = "field.vaultsecret"
	textFieldVaultAction   kittui.TextID = "field.vaultaction"
	textFieldVaultNew      kittui.TextID = "field.vaultnew"
	textHintVaultPass      kittui.TextID = "hint.vaultpass"
	textHintVaultMode      kittui.TextID = "hint.vaultmode"
	textHintVaultSecret    kittui.TextID = "hint.vaultsecret"
	textHintVaultNew       kittui.TextID = "hint.vaultnew"
	textHintVaultAction    kittui.TextID = "hint.vaultaction"
	textVaultModeMachine   kittui.TextID = "vault.mode.machine"
	textVaultModeStrict    kittui.TextID = "vault.mode.strict"
	textVaultKindPass      kittui.TextID = "vault.kind.pass"
	textVaultKindRecovery  kittui.TextID = "vault.kind.recovery"
	textVaultActStrictOn   kittui.TextID = "vault.act.stricton"
	textVaultActStrictOff  kittui.TextID = "vault.act.strictoff"
	textVaultActPass       kittui.TextID = "vault.act.pass"
	textVaultActRecovery   kittui.TextID = "vault.act.recovery"
	textVaultActRenew      kittui.TextID = "vault.act.renew"
	textAskVaultRenew      kittui.TextID = "ask.vaultrenew"
	textWhatVaultRenew     kittui.TextID = "what.vaultrenew"
	textDoneVaultRenew     kittui.TextID = "done.vaultrenew"
	textProblemVaultEmpty  kittui.TextID = "problem.vaultempty"
	textProblemVaultRepeat kittui.TextID = "problem.vaultrepeat"
	textAskVaultSetup      kittui.TextID = "ask.vaultsetup"
	textWhatVaultSetup     kittui.TextID = "what.vaultsetup"
	textAskVaultUnlock     kittui.TextID = "ask.vaultunlock"
	textWhatVaultUnlock    kittui.TextID = "what.vaultunlock"
	textAskVaultStrictOn   kittui.TextID = "ask.vaultstricton"
	textWhatVaultStrictOn  kittui.TextID = "what.vaultstricton"
	textAskVaultStrictOff  kittui.TextID = "ask.vaultstrictoff"
	textWhatVaultStrictOff kittui.TextID = "what.vaultstrictoff"
	textAskVaultPass       kittui.TextID = "ask.vaultpass"
	textWhatVaultPass      kittui.TextID = "what.vaultpass"
	textAskVaultRecovery   kittui.TextID = "ask.vaultrecovery"
	textWhatVaultRecovery  kittui.TextID = "what.vaultrecovery"
	textDoneVaultSetup     kittui.TextID = "done.vaultsetup"
	textDoneVaultUnlock    kittui.TextID = "done.vaultunlock"
	textDoneVaultStrictOn  kittui.TextID = "done.vaultstricton"
	textDoneVaultStrictOff kittui.TextID = "done.vaultstrictoff"
	textDoneVaultPass      kittui.TextID = "done.vaultpass"
	textDoneVaultRecovery  kittui.TextID = "done.vaultrecovery"
	textVaultRecoveryKey   kittui.TextID = "vault.recoverykey"
	textVaultRecoveryOnce  kittui.TextID = "vault.recoveryonce"
)

func vaultStateEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyVault:          "vault",
		textVaultOpenMachine:  "Vault: open. It encrypts the credentials of the host and opens by itself after a restart.",
		textVaultOpenStrict:   "Vault: open, strict. After a restart only a person opens it. {vault} changes how it opens, the passphrase or the recovery key.",
		textVaultLocked:       "Vault: LOCKED, %s. The credentials of the host cannot be used, so its channels cannot send. {vault} opens it with the passphrase or the recovery key.",
		textVaultPlain:        "Credentials without a vault: %d credential(s) of the host lie unencrypted. {vault} sets up a vault that encrypts them.",
		textVaultNone:         "Vault: not set up. {vault} sets it up before the first credentials of the host are stored.",
		textVaultUnreadable:   "Vault: cannot be read (%s).",
		textVaultReasonStrict: "only a person opens it",
		textVaultReasonNoKey:  "systemd passed no machine key",
		textVaultReasonWrong:  "the machine key does not open it",
		textVaultReasonFailed: "it could not be read, see the log of the host service",
		textVaultWaiting:      "The vault has not been read yet.",
		textVaultRenew:        "Keys: a key of the vault is still an X25519 key, so its move to the hybrid key that also resists future quantum computers is open. The vault works as before. The action Renew keys on this page, or sudo qhost vault renew-keys, finishes it.",
	}
}

func vaultFormEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textTitleVaultSetup:    "Set up the vault",
		textTitleVaultUnlock:   "Open the vault",
		textTitleVaultChange:   "Change the vault",
		textFieldVaultPass:     "Passphrase",
		textFieldVaultRepeat:   "Repeat the passphrase",
		textFieldVaultMode:     "Opens after a restart",
		textFieldVaultKind:     "Open with",
		textFieldVaultSecret:   "Passphrase or recovery key",
		textFieldVaultAction:   "Change",
		textFieldVaultNew:      "New passphrase",
		textHintVaultPass:      "hidden, needed to change the vault later. The recovery key opens it if you forget it",
		textHintVaultMode:      "by the machine key: the host service opens it itself, a key only root reads. strict: only a person opens it",
		textHintVaultSecret:    "hidden, pasted here and never stored on the server",
		textHintVaultNew:       "only for the passphrase change, hidden",
		textHintVaultAction:    "every change asks for the passphrase. The passphrase and recovery key are not stored on the server",
		textVaultModeMachine:   "machine key",
		textVaultModeStrict:    "strict, only a person",
		textVaultKindPass:      "passphrase",
		textVaultKindRecovery:  "recovery key",
		textVaultActStrictOn:   "strict on: only a person opens it",
		textVaultActStrictOff:  "strict off: machine key opens it",
		textVaultActPass:       "change the passphrase",
		textVaultActRecovery:   "replace the recovery key",
		textVaultActRenew:      "Renew keys",
		textAskVaultRenew:      "Renew the keys of the vault?",
		textWhatVaultRenew:     "The recovery key is replaced and, unless the vault is strict, a new machine key is made and stored where only root reads it. The old keys stop working at once. The new recovery key is shown once.",
		textDoneVaultRenew:     "The keys are renewed.",
		textProblemVaultEmpty:  "Enter a value.",
		textProblemVaultRepeat: "The two entries differ.",
		textAskVaultSetup:      "Set up the vault with this passphrase?",
		textWhatVaultSetup:     "The credentials of the host move into the vault and are removed unencrypted. The recovery key is shown once. Keep it where the server does not hold it.",
		textAskVaultUnlock:     "Open the vault?",
		textWhatVaultUnlock:    "The host service opens its vault with what you gave. Nothing is written to the server.",
		textAskVaultStrictOn:   "Let only a person open the vault?",
		textWhatVaultStrictOn:  "The stored machine key is deleted. After a restart the vault stays locked until someone opens it here or with qhost vault unlock.",
		textAskVaultStrictOff:  "Let the machine key open the vault?",
		textWhatVaultStrictOff: "A new machine key is made and stored where only root reads it. After a restart the host service opens the vault itself.",
		textAskVaultPass:       "Change the passphrase of the vault?",
		textWhatVaultPass:      "The recovery key and the machine key stay valid.",
		textAskVaultRecovery:   "Replace the recovery key?",
		textWhatVaultRecovery:  "The old recovery key stops working at once. The new one is shown once.",
		textDoneVaultSetup:     "The vault is set up.",
		textDoneVaultUnlock:    "The vault is open.",
		textDoneVaultStrictOn:  "Only a person opens the vault now.",
		textDoneVaultStrictOff: "The machine key opens the vault now.",
		textDoneVaultPass:      "The passphrase is changed.",
		textDoneVaultRecovery:  "The recovery key is replaced.",
		textVaultRecoveryKey:   "Recovery key: %s",
		textVaultRecoveryOnce:  "It is shown only now. Keep it where the server does not hold it.",
	}
}

func vaultStateGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyVault:          "Tresor",
		textVaultOpenMachine:  "Tresor: offen. Er verschlüsselt die Zugangsdaten des Hosts und öffnet sich nach einem Neustart selbst.",
		textVaultOpenStrict:   "Tresor: offen, streng. Nach einem Neustart öffnet ihn nur ein Mensch. {vault} ändert, wie er öffnet, die Passphrase oder den Wiederherstellungsschlüssel.",
		textVaultLocked:       "Tresor: GESPERRT, %s. Die Zugangsdaten des Hosts sind nicht nutzbar, seine Kanäle können nicht senden. {vault} öffnet ihn mit Passphrase oder Wiederherstellungsschlüssel.",
		textVaultPlain:        "Zugangsdaten ohne Tresor: %d Zugangsdaten des Hosts liegen unverschlüsselt. {vault} richtet einen Tresor ein, der sie verschlüsselt.",
		textVaultNone:         "Tresor: nicht eingerichtet. {vault} richtet ihn ein, bevor die ersten Zugangsdaten des Hosts gespeichert werden.",
		textVaultUnreadable:   "Tresor: nicht lesbar (%s).",
		textVaultReasonStrict: "nur ein Mensch öffnet ihn",
		textVaultReasonNoKey:  "systemd hat keinen Maschinenschlüssel übergeben",
		textVaultReasonWrong:  "der Maschinenschlüssel öffnet ihn nicht",
		textVaultReasonFailed: "er ließ sich nicht lesen, siehe das Log des Host-Dienstes",
		textVaultWaiting:      "Der Tresor wurde noch nicht gelesen.",
		textVaultRenew:        "Schlüssel: Ein Schlüssel des Tresors ist noch ein X25519-Schlüssel, daher ist seine Umstellung auf den hybriden Schlüssel offen, der auch künftigen Quantencomputern standhält. Der Tresor funktioniert wie bisher. Die Aktion Schlüssel erneuern auf dieser Seite oder sudo qhost vault renew-keys schließt sie ab.",
	}
}

func vaultFormGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textTitleVaultSetup:    "Tresor einrichten",
		textTitleVaultUnlock:   "Tresor öffnen",
		textTitleVaultChange:   "Tresor ändern",
		textFieldVaultPass:     "Passphrase",
		textFieldVaultRepeat:   "Passphrase wiederholen",
		textFieldVaultMode:     "Öffnet nach einem Neustart",
		textFieldVaultKind:     "Öffnen mit",
		textFieldVaultSecret:   "Passphrase oder Wiederherstellungsschlüssel",
		textFieldVaultAction:   "Ändern",
		textFieldVaultNew:      "Neue Passphrase",
		textHintVaultPass:      "verborgen, später nötig, um den Tresor zu ändern. Der Wiederherstellungsschlüssel öffnet ihn, wenn du sie vergisst",
		textHintVaultMode:      "per Maschinenschlüssel: der Host-Dienst öffnet ihn selbst, ein Schlüssel nur für root. streng: nur ein Mensch öffnet ihn",
		textHintVaultSecret:    "verborgen, hier eingefügt und nie auf dem Server gespeichert",
		textHintVaultNew:       "nur für den Wechsel der Passphrase, verborgen",
		textHintVaultAction:    "jede Änderung fragt die Passphrase ab. Passphrase und Wiederherstellungsschlüssel werden nicht auf dem Server gespeichert",
		textVaultModeMachine:   "Maschinenschlüssel",
		textVaultModeStrict:    "streng, nur ein Mensch",
		textVaultKindPass:      "Passphrase",
		textVaultKindRecovery:  "Wiederherstellungsschlüssel",
		textVaultActStrictOn:   "streng an: nur ein Mensch öffnet ihn",
		textVaultActStrictOff:  "streng aus: Maschinenschlüssel öffnet ihn",
		textVaultActPass:       "Passphrase ändern",
		textVaultActRecovery:   "Wiederherstellungsschlüssel ersetzen",
		textVaultActRenew:      "Schlüssel erneuern",
		textAskVaultRenew:      "Die Schlüssel des Tresors erneuern?",
		textWhatVaultRenew:     "Der Wiederherstellungsschlüssel wird ersetzt und, außer im strengen Modus, entsteht ein neuer Maschinenschlüssel, der dort liegt, wo nur root ihn liest. Die alten Schlüssel gelten sofort nicht mehr. Der neue Wiederherstellungsschlüssel erscheint einmal.",
		textDoneVaultRenew:     "Die Schlüssel sind erneuert.",
		textProblemVaultEmpty:  "Gib einen Wert ein.",
		textProblemVaultRepeat: "Die beiden Eingaben sind verschieden.",
		textAskVaultSetup:      "Den Tresor mit dieser Passphrase einrichten?",
		textWhatVaultSetup:     "Die Zugangsdaten des Hosts wandern in den Tresor und werden unverschlüsselt entfernt. Der Wiederherstellungsschlüssel erscheint einmal: bewahre ihn dort auf, wo der Server ihn nicht hat.",
		textAskVaultUnlock:     "Den Tresor öffnen?",
		textWhatVaultUnlock:    "Der Host-Dienst öffnet seinen Tresor mit dem Eingegebenen. Auf den Server wird nichts geschrieben.",
		textAskVaultStrictOn:   "Den Tresor nur von einem Menschen öffnen lassen?",
		textWhatVaultStrictOn:  "Der gespeicherte Maschinenschlüssel wird gelöscht. Nach einem Neustart bleibt der Tresor gesperrt, bis ihn jemand hier oder mit qhost vault unlock öffnet.",
		textAskVaultStrictOff:  "Den Tresor vom Maschinenschlüssel öffnen lassen?",
		textWhatVaultStrictOff: "Ein neuer Maschinenschlüssel entsteht und liegt dort, wo nur root ihn liest. Nach einem Neustart öffnet der Host-Dienst den Tresor selbst.",
		textAskVaultPass:       "Die Passphrase des Tresors ändern?",
		textWhatVaultPass:      "Wiederherstellungsschlüssel und Maschinenschlüssel bleiben gültig.",
		textAskVaultRecovery:   "Den Wiederherstellungsschlüssel ersetzen?",
		textWhatVaultRecovery:  "Der alte Wiederherstellungsschlüssel gilt sofort nicht mehr. Der neue erscheint einmal.",
		textDoneVaultSetup:     "Der Tresor ist eingerichtet.",
		textDoneVaultUnlock:    "Der Tresor ist offen.",
		textDoneVaultStrictOn:  "Den Tresor öffnet jetzt nur ein Mensch.",
		textDoneVaultStrictOff: "Den Tresor öffnet jetzt der Maschinenschlüssel.",
		textDoneVaultPass:      "Die Passphrase ist geändert.",
		textDoneVaultRecovery:  "Der Wiederherstellungsschlüssel ist ersetzt.",
		textVaultRecoveryKey:   "Wiederherstellungsschlüssel: %s",
		textVaultRecoveryOnce:  "Er erscheint nur jetzt. Bewahre ihn dort auf, wo der Server ihn nicht hat.",
	}
}

func vaultEnglish() map[kittui.TextID]string {
	return joinTexts(vaultStateEnglish(), vaultFormEnglish())
}

func vaultGerman() map[kittui.TextID]string { return joinTexts(vaultStateGerman(), vaultFormGerman()) }
