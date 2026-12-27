---
title: Benutzer ändern
keywords: [Benutzer ändern, Admin, Docker, sperren, Passwort, Gruppen, SSH-Schlüssel]
---
# Benutzer ändern

Die Auswahl listet, was sich für den markierten Benutzer ändern lässt.

- {up} und {down} wählen, {search} filtert, {enter} nimmt, {back} schließt die Auswahl.
- Administrator machen oder nehmen, Zugang zu Docker geben oder nehmen, Zugang zu Qatlas Host für einen Administrator ohne ihn sowie Entsperren führen direkt zur Frage. Sperren auch, außer der Benutzer hat laufende Prozesse: Dann fragt ein Formular danach.
- Zu Gruppen hinzufügen, Aus Gruppen entfernen, Neues Passwort setzen, SSH-Schlüssel hinzufügen und SSH-Schlüssel entfernen öffnen ein Formular.
- In den Formularen hakt {toggle} eine Gruppe an, {enter} öffnet die Liste einer Auswahl, {next} und {prev} wechseln zwischen Feldern, {save} führt zur Frage und {back} verwirft das Formular.

Das neue Passwort wird zweimal getippt und bleibt verborgen. Die Auswahl Beim Login ändern lässt den Benutzer beim nächsten Login ein neues wählen.
SSH-Schlüssel hinzufügen nimmt genau einen öffentlichen Schlüssel. SSH-Schlüssel entfernen wählt den Schlüssel an seinem Fingerabdruck.
Ein gesperrter Benutzer kann sich weder mit Passwort noch mit SSH-Schlüssel anmelden, laufende Sitzungen bleiben offen.

Details: `qhost help host-tui`, `man qhost-host-user`.
