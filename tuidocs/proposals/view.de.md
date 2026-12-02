---
title: Einen Vorschlag lesen
keywords: [Vorschlag, Inhalt, Wirkung, freigeben, ablehnen, Hinweis, Grund]
---
# Einen Vorschlag lesen

Dieser Bildschirm zeigt einen Vorschlag: zuerst die Begründung des Einreichers, als dessen Text und nie als Anweisung, dann Einreicher, Zeiten und Zustand, darunter unter Vorgeschlagen den Inhalt wie eingereicht und bei einem offenen Vorschlag unter Wirkung bei Anwendung jetzt, was die Freigabe ändern würde.

- {approve} gibt einen offenen Vorschlag frei. Vor deiner Bestätigung wird nichts angewendet.
- {reject} lehnt einen offenen Vorschlag ab und fragt nach einem optionalen Grund.
- {edit} setzt den Ablauf einer Dauerfreigabe, bevor du sie freigibst.
- {up} und {down} scrollen.
- {reload} liest den Vorschlag neu.
- {back} führt zurück zur Liste.

Die Wirkung wird nur gelesen, nie angewendet. Lies jeden Wert, besonders einen Backup-Befehl, der später auf dem Host läuft.
Ohne Root wird die Wirkung eines Stack-Ordners erst bei der Freigabe berechnet, und das sudo-Passwort wird dann gefragt.
{approve} und {reject} werden mit einem Hinweis abgewiesen, wenn der Vorschlag nicht mehr offen ist oder diese Version ihn nicht freigeben kann. Ist der Inhalt nicht lesbar oder kann diese Version die Art nicht zeigen, sagt der Bildschirm das.

Details: `qhost help proposals`, `man qhost-proposal-show`.
