---
title: "1. Backup-Ziel mit Schlüssel anbinden"
keywords: [Ziel anbinden, Repository, Schlüssel]
---
# 1. Backup-Ziel mit Schlüssel anbinden

{enter} fragt nach Name und Art des Ziels, dem Zugang und dem Schlüssel seiner Backups. Das Formular steht auf einem vorhandenen Repository. Qatlas Host öffnet es mit dem Schlüssel, legt ihn verschlüsselt auf diesem Host ab und ändert im Repository nichts. Ein falscher Schlüssel richtet nichts ein.

Du brauchst den Schlüssel, den du beim Anlegen der Backups des alten Servers gesichert hast. Ohne ihn kann niemand sie lesen, auch Qatlas Host nicht.

Danach liest Qatlas Host die Stände und geht zum nächsten Schritt. Auf der Kommandozeile: `sudo qhost backup target add` mit `--existing`.
