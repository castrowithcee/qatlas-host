---
title: Konflikt abbrechen
keywords: [Konflikt, abbrechen, Merge, Rebase, Cherry-pick, ungemergt]
---
# Konflikt abbrechen

Ein Stack-Ordner kann einen offen gebliebenen Merge, Rebase, Cherry-pick, Revert oder eine Mailbox-Anwendung enthalten, oder ungemergte Pfade nach einem Stash-Pop mit Konflikt. Die Liste der Änderungen nennt die Operation, etwa „Merge offen“, und markiert die ungemergten Pfade mit !.

Die Frage nennt die Operation und die Pfade. Der Abbruch setzt den Ordner auf den Stand vor der Operation zurück. Lösungen, die du in diesen Pfaden von Hand gemacht hast, sind verloren und lassen sich nicht zurückholen. Dateien, die nicht versioniert sind, bleiben unberührt.

{yes} bricht ab. {no} bricht die Frage ab, und {enter} nimmt die markierte Antwort, das ist Abbrechen.

Ohne root zeigt die Frage den sudo-Befehl, den Ja ausführt. Danach wird die Liste neu gelesen. Hat sich der Konflikt seit dem Lesen der Liste geändert, wird nichts abgebrochen und die Liste neu gelesen. Ein laufender Lauf eines Stacks des Ordners lehnt den Abbruch ab.

Solange ein Konflikt offen ist, sind Committen und Verwerfen abgelehnt, und die Ablehnung verweist auf {abortconflict}.

Details: `qhost help sources`, `man qhost-source-abort`.
