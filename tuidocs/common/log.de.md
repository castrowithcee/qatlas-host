---
title: Container- und Dienstlog
keywords: [Log, Ausgabe, Container, Dienst, Stufe, Diagnose, Zeitraum]
---
# Container- und Dienstlog

Diese Ansicht zeigt Zeilen, die mit der Zeit eintreffen: die Ausgabe eines Containers in Container, die zusammengeführte Ausgabe aller Container eines Stacks in den Stack-Details und in Läufe das Log des Deploy-Dienstes mit der Stufe jedes Eintrags.

- {up}, {down}, {pageup}, {pagedown}, {first} und {last} blättern.
- {log.follow} folgt der neuesten Zeile. {log.filter} wählt den Zeitraum.
- {search} durchsucht die Zeilen, {log.next} und {log.prev} springen zwischen Treffern.
- {log.wrap} bricht lange Zeilen um, {log.time} zeigt die Zeitspalte.
- {savelog} speichert die Zeilen der Ansicht als neue Datei. {reload} liest neu. {back} schließt das Log.
- Deploy-Dienst: {loglevel} schaltet die niedrigste gezeigte Stufe weiter (alle, info, warn, error).
- Deploy-Dienst: {diagnose} sammelt ein Diagnosepaket und speichert es als Datei.

Das Paket enthält Hostnamen und Pfade, prüfe es daher, bevor du es weitergibst. Ein zweiter Druck während des Laufs sagt nur, dass er noch läuft.
