---
title: Webhooks eines Stacks
keywords: [Webhook, Hook, Adresse, Empfänger, Auslöser]
---
# Webhooks eines Stacks

Ein Webhook ist eine geheime Adresse. Ein POST-Aufruf von ihr ohne Inhalt lässt Qatlas Host den Stack prüfen.

- {hookadd} fragt, ob der Stack einen Webhook bekommen soll. {yes} legt ihn an, {no} oder {enter} bricht ab. Ein Dialog zeigt danach die neue Adresse, {no} oder {enter} schließt ihn.
- {hookremove} öffnet die Liste der Hooks des Stacks, und die Wahl eines Hooks öffnet seine Frage. {yes} entfernt ihn, {no} oder {enter} bricht ab.

Beide Tasten wirken, sobald unter Deployment > Webhooks ein Webhook-Empfänger eingerichtet ist. Ein Hook wirkt nur mit dem Auslöser Abfrage oder Nur Webhook, und das Feld warnt, solange der Auslöser Wartungsfenster ist.
Die neue Adresse erscheint einmal und nicht wieder, kopiere sie also zuerst.
Ein entfernter Hook wirkt nach spätestens zehn Sekunden nicht mehr, und das lässt sich nicht rückgängig machen. Ein Stack ohne Hooks bekommt stattdessen eine Meldung statt der Liste.

Details: `qhost help hook-setup`, `man qhost-hook-add`.
