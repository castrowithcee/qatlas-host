---
title: Qatlas Host aktualisieren
keywords: [update, qhost, Version, Release, installieren, Neustart, sudo]
---
# Qatlas Host aktualisieren

{update} aktualisiert auf jeder Seite Qatlas Host selbst. Es fragt zuerst den Release-Server, ob es ein neueres Release gibt, ohne root und ohne etwas zu ändern. Gibt es keins, sagt das ein Hinweis.

- Mit einem neueren Release nennt eine Frage beide Versionen und den genauen Befehl, `qhost update --confirm --yes --output json`, über sudo oder als root ohne. Die Frage sagt, dass ein Release von GitHub geladen wird und der Deploy-Dienst neu startet.
- {yes} installiert es, {no} und {enter} brechen ab.
- Danach nennt die Oberfläche die neue Version und dass sie neu gestartet werden muss. Sie läuft bis dahin auf der alten Version weiter und startet nicht selbst neu. {yes} beendet, {no} schließt die Meldung. Die Verbindung zum Deploy-Dienst kann beim Neustart kurz abbrechen.

## Vor einer Installation

Korrekturen an Rezepten kommen nur mit einem Release. Gibt es ein neueres stabiles Release, fragen das Installieren oder Übernehmen eines Rezepts, das Installieren einer Sammlung und eine Einrichtung aus Datei oder Profil mit Rezepten zuerst nach, nachdem du die Änderung bestätigt hast.

- {yes} aktualisiert zuerst Qatlas Host, wie oben. Starte danach die Oberfläche neu und installiere dann.
- {installanyway} führt die Installation so aus, wie sie bestätigt wurde.
- {no} und {enter} brechen sie ab.

Ohne Netz, bei einem Fehler und mit abgeschalteter Prüfung auf neue Releases (Einstellungen > Allgemein oder `QHOST_NO_UPDATE_CHECK=1`) wird nicht gefragt.

Das Update der markierten Stacks liegt auf {stackupdate}.
