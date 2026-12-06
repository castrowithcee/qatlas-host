---
title: Host-Kanäle
keywords: [Host, Kanäle, Benachrichtigungen, Webhook, Slack, Telegram, SMTP, Ereignisse, Test]
---
# Host-Kanäle

Dieser Reiter listet die Benachrichtigungskanäle des Hosts selbst. Sie gehören dem Host-Dienst und funktionieren auf einem Host ohne Deploy-Dienst. Die Kanäle eines Deploy-Dienstes stehen unter Benachrichtigungen.

- {up} und {down} wählen einen Kanal.
- {new} legt einen Kanal an, {edit} ändert den gewählten, {test} sendet eine Testnachricht darüber und {delete} entfernt ihn mit seinen gespeicherten Geheimnissen. Formulare und Fragen sind die von Benachrichtigungen.
- Ohne root zeigt die Frage den Befehl `sudo qhost notify`, der läuft. Ein Vorschlag eines Agenten für einen Kanal des Hosts wird unter System, Vorschläge freigegeben.
- {reload} liest die Liste neu.

Die geheimen Teile eines Kanals sind verborgen und werden nie wieder angezeigt.

Details: `qhost help notifications`, `man qhost-notify`.
