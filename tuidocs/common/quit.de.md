---
title: Beenden und kopieren
keywords: [beenden, verlassen, Strg+C, ungespeichert, läuft, kopieren, Zwischenablage, Auswahl]
---
# Beenden und kopieren

{quit} und {forcequit} beenden die Oberfläche sofort. Nur wenn beim Beenden etwas verloren ginge, kommt zuerst eine Frage. In einem Textfeld beendet nur {forcequit}, weil {quit} dort einen Buchstaben tippt.

- Die Frage nennt, was verloren ginge: ein Formular mit ungespeicherten Änderungen, auch ein Seitenformular, dessen Fokus auf der Seitenleiste liegt, Stacks einer Aktion oder eines Commits, die noch nacheinander starten sollen, oder ein Befehl als root oder eine hier gestartete Änderung, die noch läuft.
- {yes} beendet trotzdem, {no} und {enter} bleiben. {forcequit} in der Frage beendet sofort.
- Ziehe die Maus über Text, um ihn zu kopieren: Die Oberfläche übergibt die Auswahl dem Terminal für die Zwischenablage. {forcequit} kopiert nicht, es beendet.

Eine Aktion, die der Deploy-Dienst ausführt, läuft nach dem Ende weiter. Eine Zeile im Terminal nennt sie dann und den Befehl, mit dem du sie verfolgst, etwa `qhost stack runs` mit dem Stack. Weitere Zeilen nennen die Stacks, die nicht mehr gestartet sind, und einen Befehl als root oder eine Änderung, die womöglich abgebrochen ist. Eine abgebrochene Änderung am Host bleibt in `sudo qhost host journal` als pending stehen.
Mit eingeschalteter Maus wählst du mit gedrückter Umschalttaste Text im Terminal selbst aus. Mit ausgeschalteter Maus in Einstellungen > Allgemein wählt das Terminal Text wie gewohnt aus.
