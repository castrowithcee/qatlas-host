---
title: Deploy-Dienst einrichten
keywords: [Deploy-Dienst, Einrichten, Reparieren, läuft nicht, rootless, System-Engine, root]
---
# Deploy-Dienst einrichten

Solange kein Deploy-Dienst eingerichtet ist, zeigen die Bereiche, die ihn brauchen, diesen Hinweis statt ihres Inhalts. {setupdeploy} öffnet den Einrichtungsdialog. Im Bereich Stacks wird er auch auf einem Host angeboten, der schon einen Dienst hat, um den einer rootless Engine hinzuzufügen.

- {yes} richtet die System-Engine ein oder bestätigt die letzte Frage. Die letzte Frage listet die Schritte, die als root laufen, und vor deiner Antwort läuft nichts.
- {rootless} wählt die rootless Engine. {up} und {down} wählen dann einen vorgeschlagenen Benutzer, und {next} vervollständigt ihn.
- {no} bricht ab. {enter} nimmt die markierte Antwort.

Ohne root fragt die Einrichtung vor dem Lauf nach dem sudo-Passwort.
Antwortet ein eingerichteter Dienst nicht, zeigt der Bereich stattdessen die Ursache. {setupdeploy} repariert den Deploy-Dienst der System-Engine. Eine rootless Instanz, die nicht antwortet, wird im Bereich genannt und hier nicht repariert. Einstellungen und System bleiben nutzbar.
Findet die Einrichtung keinen Schritt zu reparieren, sagt der Hinweis das. Das Dienstlog nennt dann den Grund: System, Log zeigt es, und die Kommandozeile zeigt es mit journalctl -u qhost-deploy.

Details: `qhost help deploy-setup`, `man qhost-deploy-service-setup`.
