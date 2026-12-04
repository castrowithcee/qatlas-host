---
title: qhost aktualisieren
keywords: [update, qhost, Version, Release, installieren, Neustart, sudo]
---
# qhost aktualisieren

{update} aktualisiert in jedem Bereich qhost selbst. Es fragt zuerst den Release-Server, ob es ein neueres Release gibt, ohne root und ohne etwas zu ändern. Gibt es keins, sagt das die Meldungszeile.

- Mit einem neueren Release nennt eine Frage beide Versionen und den genauen Befehl, qhost update --confirm --yes --output json, über sudo oder als root ohne. Die Frage sagt, dass ein Release von GitHub geladen wird und der Deploy-Dienst neu startet.
- {yes} installiert es, {no} und {enter} brechen ab.
- Danach nennt die Oberfläche die neue Version und dass sie neu gestartet werden muss. Sie läuft bis dahin auf der alten Version weiter und startet nicht selbst neu. {yes} beendet, {no} schließt die Meldung. Die Verbindung zum Deploy-Dienst kann beim Neustart kurz abbrechen.

Das Update der markierten Stacks liegt auf {stackupdate}.
