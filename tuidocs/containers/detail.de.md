---
title: Container-Details
keywords: [Details, Healthcheck, Ports, Mounts, Netzwerke, Labels, Compose-Dateien, Env-Dateien]
---
# Container-Details

Die Details zeigen einen Container: seine Gruppe, Zustand, Image, Laufzeit, Neustarts durch die Container-Engine und Neustarts durch Qatlas Host nach einem Ausfall in den letzten 7 Tagen, dann die Abschnitte Healthcheck, Ports, Mounts, Netzwerke, Labels und Umgebungsvariablen. Bei einem Container eines eigenen Stacks kommt das Feld Auslastung nach dem Healthcheck. Der Bildschirm liest alle paar Sekunden neu.

- {up}, {down}, {pageup} und {pagedown} scrollen die Seite.
- {containerlogs} öffnet das Log dieses Containers.
- {stackstart}, {stackstop} und {stackrestart} starten, stoppen oder starten ihn neu, nach einer Frage wie in der Liste. Die Details zeigen danach den neuen Zustand.
- {new} übernimmt das fremde Projekt dieses Containers, siehe die Seite zum Übernehmen eines Projekts.
- {statsperiod} wechselt den Zeitraum des Feldes Auslastung: 24 Stunden, 7 Tage (die erste Wahl), 30 Tage oder 90 Tage. Es zeigt die Spitze, den Wert, unter dem 95 von 100 Messungen blieben („meist höchstens“), das Limit oder „kein Limit“ und den Anteil des Limits, den die Spitze brauchte, ab 80 % mit einer Warnung.
- {stackdetail} öffnet die Details des eigenen Stacks dieses Containers.
- {reload} liest die Details sofort neu.
- {back} führt zurück zur Liste.

Kommando und Ausgabe des Healthchecks stehen so da, wie der Container sie liefert, und können Secrets enthalten.
Ein Container eines fremden Projekts zeigt außerdem seinen Ordner und die Abschnitte Compose-Dateien und Env-Dateien, wie die Labels des Projekts sie nennen.

Details: `qhost help containers`, `man qhost-container-show`, `man qhost-container-stats`.
