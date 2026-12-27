---
title: Deploy-Dienst einrichten
keywords: [Deploy-Dienst, Einrichten, Reparieren, Doctor, Befunde, läuft nicht, rootless, System-Engine, root]
---
# Deploy-Dienst einrichten

Solange kein Deploy-Dienst eingerichtet ist, zeigen die Seiten, die ihn brauchen, diesen Hinweis statt ihres Inhalts. Der Deploy-Dienst rollt deine Stacks aus und hält sie aktuell. Er läuft als eigener Systembenutzer, getrennt vom Host-Dienst, und hat Zugriff auf Docker. {setupdeploy} öffnet den Einrichtungsdialog. In Deployment > Stacks wird er auch auf einem Host angeboten, der schon einen Dienst hat, um den einer rootless Engine hinzuzufügen.

- {yes} richtet die System-Engine ein oder bestätigt die letzte Frage. Die letzte Frage listet die Schritte, die als root laufen, und vor deiner Antwort läuft nichts.
- {rootless} wählt die rootless Engine. {up} und {down} wählen dann einen vorgeschlagenen Benutzer, und {next} vervollständigt ihn.
- {no} bricht ab. {enter} nimmt die markierte Antwort.

Ohne root fragt die Einrichtung vor dem Lauf nach dem sudo-Passwort.
Antwortet ein eingerichteter Dienst nicht, zeigt die Seite stattdessen die Ursache, und Host und Einstellungen bleiben nutzbar. {setupdeploy} öffnet dann die Befunde des Doctors, gefiltert auf den Deploy-Dienst, mit Ursache und nächstem Schritt zu jedem. Eine Reparatur läuft erst nach deinem Ja zu ihrem Plan, danach zeigt die Ansicht den neuen Stand.
Der Befehl `:go doctor` öffnet dieselben Befunde auf jeder Seite, ungefiltert, auch für eine rootless Instanz, die nicht antwortet. Auch das Dienstlog nennt den Grund: Host > Protokoll zeigt es, und die Kommandozeile zeigt es mit `journalctl -u qhost-deploy`.

Details: `qhost help deploy-setup`, `man qhost-deploy-service-setup`.
