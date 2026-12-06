---
title: Benachrichtigungen
keywords: [Benachrichtigungen, Kanäle, Webhook, Slack, Telegram, SMTP, Ereignisse, Test, Instanz]
---
# Benachrichtigungen

Dieser Reiter listet die Benachrichtigungskanäle mit Name, Typ, Ereignissen, Wartezeit und Ziel. Ein Kanal meldet Ereignisse eines Deploy-Dienstes.

- {up} und {down} wählen einen Kanal.
- {new} legt einen Kanal in zwei Schritten an. Das erste Formular fragt Name, Typ (webhook, slack, telegram oder smtp) und Ereignisse ab. {left} und {right} wählen den Typ, {toggle} hakt ein Ereignis an, und keines angehakt heißt alle. {save} führt weiter zu Einstellungen des Kanals, das fragt, was der Typ braucht, die Wartezeit in Sekunden (60 bei smtp, telegram und slack; ein Webhook ist fest 0 und sendet jedes Ereignis sofort), die Sofortigen Ereignisse (rollback-failed und recovery-failed, wenn nichts anderes angehakt ist; sie warten nie) und Logs mitsenden (standardmäßig aus; an fügt rolled-back und rollback-failed die letzten 10 Logzeilen jedes nicht bereiten Containers hinzu, die Secrets der Anwendungen enthalten können und den Host verlassen). {next} und {prev} wechseln zwischen den Feldern, {save} prüft das Formular, {back} verwirft es.
- Das letzte {save} fragt, ob der Kanal angelegt wird. {yes} legt ihn an, {no} bricht ab.
- {edit} ändert den gewählten Kanal: seine Ereignisse, Wartezeit, Sofortige Ereignisse und die Einstellungen seines Typs, die kein Geheimnis sind. Unberührte Felder bleiben, wie gespeichert, nichts angehakt lässt die gespeicherte Liste, wie sie ist, und die geheimen Teile bleiben, wie sie sind, und werden nicht abgefragt. {save} fragt, ob der Kanal geändert wird, {yes} ändert ihn.
- {test} fragt, ob eine kurze Testnachricht über den gewählten Kanal gesendet wird, ohne Wiederholung. {yes} sendet sie.
- {delete} fragt, ob der gewählte Kanal mit seinen gespeicherten Geheimnissen entfernt wird. {yes} entfernt ihn.
- Über der Liste sagt der Reiter, ob dieser Deploy-Dienst den Kanälen des Hosts folgt. Ein Dienst, der folgt, übergibt seine Ereignisse dem Host-Dienst und sendet nichts über seine eigenen Kanäle, die bleiben, wie sie sind, und ruhen. Ein neuer Dienst der System-Engine folgt, die Instanz einer rootless Engine behält ihre eigenen Kanäle. {followhost} fragt, ob umgeschaltet wird, {yes} schaltet um. Das Umschalten braucht root, ohne root zeigt die Frage den Befehl `sudo qhost notify follow`, der es ausführt. Die Kanäle des Hosts stehen auf ihrem eigenen Reiter.
- {instance} wählt den Deploy-Dienst, dessen Kanäle der Reiter zeigt, wo mehrere existieren. {reload} liest die Liste neu.

Die geheimen Teile eines Kanals sind verborgen und werden nie wieder angezeigt.

Details: `qhost help notifications`, `man qhost-notify`.
