---
title: Merge-Konflikt lösen
keywords: [Konflikt, lösen, Merge, meins, ihres, bearbeiten, Konfliktmarken, Merge committen, Push]
---
# Merge-Konflikt lösen

Solange ein Merge in einem Stack-Ordner offen ist, markiert die Liste der Änderungen jeden ungemergten Pfad mit ! und bietet für den markierten Pfad diese Tasten an. Jede andere offene Operation, etwa ein Rebase oder Cherry-pick, lässt sich nur abbrechen.

- {takemine} nimmt die Datei des ausgecheckten Zweigs. {taketheirs} nimmt die Datei des gemergten Zweigs. Ein Zweig ohne diese Datei löscht sie. Änderungen in der Datei sind verloren.
- {editconflict} übergibt die Datei an deinen Editor. Nach dem Speichern fragt die Rückfrage, ob der Pfad mit der Datei gelöst werden soll, wie du sie bearbeitet hast. Es dürfen keine Konfliktmarken mehr darin stehen, sonst wird nichts geändert und die Ablehnung nennt die Datei.

Jedes Lösen fragt zuerst. Ohne root zeigt die Rückfrage den sudo-Befehl, den Ja ausführt. Der Befehl liest den Merge selbst, wie es root tut. Hat sich der Merge oder die Datei seit dem Lesen der Liste geändert, wird nichts geändert und die Liste neu gelesen. Ein laufender Lauf eines Stacks des Ordners lehnt es ab.

Ist kein Pfad mehr im Konflikt, committet {commitmerge} den Merge. Die Rückfrage nennt, dass der Merge ins Remote gepusht wird und es danach kein Undo gibt. qhost prüft, dass jeder Stack des Ordners lädt und kein Secret mitgeht. Der Merge wird mit beiden Eltern committet, und die Stacks laufen wieder. Bis zum Commit nimmt {abortconflict} den ganzen Merge zurück.

Details: `qhost help sources`, `man qhost-source-resolve`, `man qhost-source-commit-merge`.
