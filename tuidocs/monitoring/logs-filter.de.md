---
title: Systemprotokoll filtern
keywords: [Filter, Logs, Journal, Dienst, Schwere, seit, bis, Text]
---
# Systemprotokoll filtern

Das Formular wählt, was die volle Ansicht von Logs zeigt. Ein leeres Feld schränkt nichts ein.

- Dienst: die systemd-Unit, etwa `ssh.service` oder `ssh`.
- Schwere: nur Fehler, Warnungen und Fehler, Hinweise und Schwereres, oder alles.
- Seit und Bis: eine Dauer zurück ab jetzt, etwa `30m` oder `2h`, oder eine Zeit wie `2026-01-02T15:04:05Z`. Seit leer heißt die letzten 24 Stunden, Bis leer heißt jetzt. {reload} auf der Zusammenfassung liest sie für denselben Zeitraum.
- Text: ein Teil der Meldung oder des Dienstes, Groß- und Kleinschreibung gleich.
- {next} und {prev} wechseln zwischen den Feldern, {enter} öffnet die Liste einer Auswahl.
- {save} liest die erste Seite mit `sudo qhost logs --full` und diesen Werten. Ein Wert, den Qatlas Host nicht annimmt, bleibt mit seinem Grund im Formular. {back} verwirft das Formular.
