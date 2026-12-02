---
title: Beenden und kopieren
keywords: [beenden, verlassen, Strg+C, ungespeichert, läuft, kopieren, Zwischenablage, Auswahl]
---
# Beenden und kopieren

{quit} und {forcequit} beenden die Oberfläche sofort. In einem Textfeld beendet nur {forcequit}, weil {quit} dort einen Buchstaben tippt.

## Die Frage vor dem Beenden

Die Oberfläche fragt nur dann zuerst, wenn beim Beenden etwas verloren ginge:

- Ein Formular hat Änderungen, die nicht gespeichert sind, auch ein Seitenformular, dessen Fokus auf der Tab-Zeile liegt.
- Eine Aktion auf mehreren Stacks hat noch Stacks vor sich. Die Oberfläche startet sie nacheinander, also starteten sie nicht mehr.
- Ein Befehl als root läuft noch. Das Beenden kann ihn abbrechen.
- Eine hier gestartete Änderung läuft noch, womöglich in mehreren Schritten.

Die Frage nennt, was verloren ginge. {yes} beendet trotzdem, {no} und {enter} bleiben. {forcequit} in der Frage beendet sofort.

## Nach dem Ende

Eine Aktion, die der Deploy-Dienst ausführt, läuft ohne die Oberfläche weiter. Nach dem Ende nennt eine Zeile im Terminal sie und den Befehl, mit dem du sie verfolgst, etwa qhost stack runs mit dem Stack. Weitere Zeilen nennen die Stacks, die nicht mehr gestartet sind, und einen Befehl als root oder eine Änderung, die womöglich abgebrochen ist. Eine abgebrochene Änderung am Host bleibt in sudo qhost host journal als pending stehen.

## Text kopieren

Ziehe die Maus über Text, um ihn zu kopieren: Die Oberfläche übergibt die Auswahl dem Terminal für die Zwischenablage. {forcequit} kopiert nicht, es beendet. Mit eingeschalteter Maus wählst du mit gedrückter Umschalttaste Text im Terminal selbst aus. Mit ausgeschalteter Maus in Einstellungen, Allgemein wählt das Terminal Text wie gewohnt aus.
