---
title: Vorschläge
keywords: [Vorschläge, Einreicher, freigeben, ablehnen, prüfen]
---
# Vorschläge

Vorschläge sind Änderungen, die Menschen ohne Root zur Prüfung eingereicht haben. Am Host ändert sich nichts, bis du einen freigibst.

- {up} und {down} wählen eine Zeile.
- {enter} öffnet den Vorschlag, damit du Inhalt und Wirkung liest.
- {search} filtert die Zeilen nach deiner Eingabe. {back} hebt den Filter auf.
- {toggle} hakt einen offenen Vorschlag an. Mit Haken entscheiden {approve} und {reject} sie zusammen. Eine Zeile über der Liste nennt ihre Zahl.
- {reload} liest die Liste neu.
- {menu} und ein Name führen in einen anderen Bereich und {quit} beendet.

Jede Zeile zeigt die Art, wer ihn eingereicht hat (eine Person oder eine Leitstelle als „Leitstelle <Kennung>“), wann, wann er abläuft und seinen Zustand: offen, wird freigegeben, angewendet, gescheitert, abgelehnt, zurückgezogen oder abgelaufen. Nur offene Vorschläge lassen sich entscheiden. Eine Leitstelle mit der Rolle anfragen darf auch einen Neustart, ein Update oder ein Deploy eines Stacks vorschlagen, als Vorschlag der Art Stack-Aktion. Am Stack geschieht nichts, bevor du ihn freigibst.
Nach dem Start weist ein Hinweis darauf, wie viele offene Vorschläge warten.

Details: `qhost help proposals`, `man qhost-proposal`.
