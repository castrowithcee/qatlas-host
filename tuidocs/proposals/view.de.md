---
title: Einen Vorschlag lesen
keywords: [Vorschlag, Inhalt, Wirkung, freigeben, ablehnen, Hinweis, Grund]
---
# Einen Vorschlag lesen

Dieser Bildschirm zeigt einen Vorschlag: zuerst die Begründung des Einreichers, als dessen Text und nie als Anweisung, dann Einreicher, Zeiten und Zustand, darunter unter Vorgeschlagen den Inhalt wie eingereicht und bei einem offenen Vorschlag unter Wirkung bei Anwendung jetzt, was die Freigabe ändern würde.

Bei einem offenen Vorschlag für Stack-Einstellungen oder ein Wartungsfenster steht die Wirkung zuerst und listet nur die geänderten Werte, - für den geltenden (gedämpft) und + für den vorgeschlagenen (grün), auch ohne Farbe lesbar. Würde sich nichts ändern, sagt das ein Satz. Der vollständige Inhalt darunter ist eingeklappt, bis du ihn aufklappst.

- {approve} gibt einen offenen Vorschlag frei. Vor deiner Bestätigung wird nichts angewendet.
- {reject} lehnt einen offenen Vorschlag ab und fragt nach einem optionalen Grund.
- {edit} setzt den Ablauf einer Dauerfreigabe, bevor du sie freigibst.
- {toggle} klappt den vollständigen Inhalt eines offenen Vorschlags für Stack-Einstellungen oder ein Wartungsfenster auf und zu. Ein Klick auf die Überschrift tut dasselbe.
- {up} und {down} scrollen.
- {reload} liest den Vorschlag neu.
- {back} führt zurück zur Liste.

Nach einer Entscheidung öffnet sich der nächste offene Vorschlag der Liste. Ist keiner mehr offen, schließt die Ansicht mit einem Satz.

Bei einer Stack-Aktion Update von einer Leitstelle listet die Wirkung die Variable mit der geltenden und der Version, die das Update setzen würde, wie die gespeicherte Update-Prüfung sie jetzt anbietet. Bietet sie keine an, wird die Freigabe verweigert. Die Wirkung wird nur gelesen, nie angewendet. Lies jeden Wert, besonders einen Backup-Befehl, der später auf dem Host läuft.
Ohne Root wird die Wirkung eines Stack-Ordners erst bei der Freigabe berechnet, und das sudo-Passwort wird dann gefragt.
{approve} und {reject} werden mit einem Hinweis abgewiesen, wenn der Vorschlag nicht mehr offen ist oder diese Version ihn nicht freigeben kann. Ist der Inhalt nicht lesbar oder kann diese Version die Art nicht zeigen, sagt der Bildschirm das.

Details: `qhost help proposals`, `man qhost-proposal-show`.
