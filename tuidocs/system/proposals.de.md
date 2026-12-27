---
title: Vorschläge
keywords: [Vorschläge, freigeben, ablehnen, Hoständerung, freie Befehle]
---
# Vorschläge

Administratoren und Agenten können eine Änderung des Hosts vorschlagen. Die Liste zeigt jeden Vorschlag mit Art, Absender, Zeit, Ablauf und Zustand.

- {up} und {down} markieren einen Vorschlag, {search} filtert die Liste. {back} hebt den Filter auf.
- {enter} zeigt den Vorschlag mit seiner Änderung und den Befehlen.
- {approve} geht zur Freigabe eines offenen Vorschlags weiter. Bei einem Benachrichtigungskanal des Hosts fragt es zuerst nach den geheimen Teilen des Kanals, der Vorschlag enthält keine.
- {reject} fragt, ob ein offener Vorschlag abgelehnt wird. {yes} lehnt mit sudo ab, {no} verwirft.
- {toggle} hakt einen offenen Vorschlag an. Ein Gerät oder ein Profil einer Control station nimmt keinen Haken an, darüber wird einzeln entschieden. Mit Haken entscheiden {approve} und {reject} sie zusammen. Eine Zeile über der Liste nennt ihre Zahl.
- {reload} liest die Vorschläge neu.

Nur offene Vorschläge lassen sich entscheiden. Nach einer Entscheidung öffnet sich der nächste offene Vorschlag der Liste. Übersicht > Vorschläge zeigt sie zusammen mit denen der Deploy-Dienste.
Ein Vorschlag freier Befehle lässt sich nur ausführen, solange Freie Vorschläge unter Einstellungen > Allgemein an ist.
Hat sich der Host oder ein Vorschlag seit dem Lesen der Liste geändert, bittet die Seite, {reload} zu drücken.

Details: `qhost help host-tui`, `man qhost-proposal`.
