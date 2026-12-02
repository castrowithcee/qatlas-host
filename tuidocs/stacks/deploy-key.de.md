---
title: Deploy-Schlüssel
keywords: [Deploy-Schlüssel, Fingerabdruck, Git-Plattform]
---
# Deploy-Schlüssel

Die Ansicht zeigt den Deploy-Schlüssel des markierten Stack-Ordners: seinen Fingerabdruck und seinen öffentlichen Schlüssel. Den öffentlichen Schlüssel trägst du auf der Git-Plattform als Deploy-Schlüssel ein, damit der Host das Repository lesen darf.

- {edit} setzt den Schlüssel: einen vorhandenen hinterlegen oder einen neuen erzeugen.
- {back} führt zur Liste zurück.
- {reload} liest den Schlüssel neu.

Ein Remote, in das du pushst, braucht Schreibzugriff.
Ohne Schlüssel sagt die Ansicht das und bietet an, einen abzulegen oder zu erzeugen. Dieselbe Ansicht öffnet sich, wenn du für einen Ordner ohne Schlüssel einen Klon oder ein Remote hinzufügst, und nichts wird dann hinzugefügt.

Details: `qhost help credentials`, `man qhost-key-generate`.
