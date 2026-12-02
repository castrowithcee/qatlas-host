---
title: Webhooks
keywords: [Webhooks, Empfänger, Adresse, lauschen, Proxy]
---
# Webhooks

Dieser Reiter zeigt den Webhook-Empfänger: ob er nicht eingerichtet ist, läuft oder nicht läuft, seine Adresse und die Zahl der Hooks. Ein Hook selbst wird in den Stack-Details zu einem Stack angelegt, nie hier.

- {new} richtet den Empfänger ein, nur solange es keinen gibt. An den Stacks ändert sich nichts. {yes} richtet ihn ein, {no} bricht ab.
- {edit} öffnet Adresse des Webhook-Empfängers mit einem Feld, geschrieben host:port mit einem Port von 1025 bis 65535. {save} prüft sie, {back} verwirft sie. Die Adresse, die schon gilt, wird abgewiesen.
- Speichern fragt, ob der Empfänger dort lauschen soll. {yes} bestätigt.
- {reload} liest den Zustand neu.

Eine Adresse, die nicht lokal ist, bekommt eine Warnung, weil der Empfänger unverschlüsseltes HTTP spricht und ein Reverse Proxy HTTPS bieten sollte.

Details: `qhost help hook-setup`, `man qhost-hook-service`.
