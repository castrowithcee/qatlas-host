---
title: Leitstellen
keywords: [Leitstelle, Leitstellen, SSH, entfernen, Zugang, Fingerabdruck]
---
# Leitstellen

Eine Leitstelle ist ein anderer Rechner, der diesem Host über SSH nur lesende Fragen stellen darf. Sie kann nichts ändern und keine Shell öffnen. Die Liste zeigt jede Leitstelle mit Kennung, Rolle, Fingerabdruck ihres Schlüssels und der Zeit ihrer letzten Anfrage, oder nie, wenn das Protokoll keine enthält. Der Schlüssel selbst wird nie gezeigt.

- {up} und {down} markieren eine Leitstelle, {search} filtert die Liste. {back} hebt den Filter auf.
- {delete} fragt, ob die markierte Leitstelle entfernt werden soll. Die Frage zeigt die genauen Befehle. {yes} führt sie mit sudo aus, {no} verwirft die Änderung.
- {reload} liest die Liste neu.

Das Entfernen löscht die Zeile der Leitstelle aus der Schlüsseldatei des Kontos qhost-control. Ihr Schlüssel wird nicht mehr angenommen und eine offene Sitzung endet. Der Reiter Änderungen listet die Änderung und nimmt sie zurück.
Das Koppeln einer Leitstelle gibt es noch nicht: Vorerst kommt ihre Zeile von Hand in diese Schlüsseldatei, was nur root kann.

Details: `qhost help host-tui`, `qhost control --help`.
