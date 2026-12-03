---
title: Webhooks
keywords: [Webhooks, Empfänger, Adresse, lauschen, Proxy]
---
# Webhooks

Dieser Reiter ist das Formular des Webhook-Empfängers. Darüber stehen, ob er nicht eingerichtet ist, läuft oder nicht läuft, und die Zahl der Hooks. Ein Hook selbst wird in den Stack-Details zu einem Stack angelegt, nie hier.

- Das Feld ist Adresse, geschrieben host:port mit einem Port von 1025 bis 65535. Die Eingabe beginnt nach ↓ oder einem Klick ins Formular, oder mit {edit}. Vor der Einrichtung ist das Feld leer und steht für die Standardadresse.
- {save} prüft die Adresse und fragt mit altem und neuem Wert nach, {back} verwirft die Änderungen und kehrt zur Reiterzeile zurück. Mit ungespeicherten Änderungen fragt es zuerst. {yes} bestätigt, {no} bricht ab. Die Adresse, die schon gilt, wird abgewiesen.
- {new} richtet den Empfänger ein, nur solange es keinen gibt, auf der Adresse des Formulars. An den Stacks ändert sich nichts.
- {reload} liest den Zustand neu.

Eine Adresse, die nicht lokal ist, bekommt eine Warnung, weil der Empfänger unverschlüsseltes HTTP spricht und ein Reverse Proxy HTTPS bieten sollte.

Details: `qhost help hook-setup`, `man qhost-hook-service`.
