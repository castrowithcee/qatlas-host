---
title: Läufe
keywords: [Läufe, Verlauf, Update, Rollback, Filter, Log]
---
# Läufe

Die Liste zeigt die Läufe des Deploy-Dienstes, die neuesten zuerst, mit Stack, Beginn, Ergebnis, Auslöser, Dauer, Lauf-ID und Tag.

- {enter} öffnet das Log des Laufs unter dem Cursor.
- {filter} beschränkt die Liste auf den unter Stacks markierten Stack und zeigt bei erneutem Drücken wieder alle Stacks. Ohne markierten Stack erscheint nur eine Warnung.
- {cancelrun} bricht den Lauf unter dem Cursor nach einer Frage ab, solange er läuft. Jeder andere Lauf bleibt unberührt.
- {rollback} setzt den Stack auf den Stand vor dem Lauf zurück und öffnet eine Frage zu den Daten des Stacks. Jeder andere Lauf als ein erfolgreicher oder nicht bereiter Update- oder Promote-Lauf zeigt nur eine Warnung.
- {servicelog} öffnet das Log des Deploy-Dienstes.
- {stackdetail} öffnet die Details des Stacks des Laufs unter dem Cursor.
- {search} filtert die Liste nach deiner Eingabe. {enter} behält den Filter, {back} hebt ihn auf.
- {up}, {down}, {pageup}, {pagedown}, {first} und {last} bewegen den Cursor.
- {reload} liest die Läufe neu.
- {menu} und ein Name führen in einen anderen Bereich.

Ein Lauf, der noch läuft, steht als läuft in der Liste.
Ein Lauf, der den Stack gestartet hat, dessen HTTP-Prüfung aber rot blieb, steht als gestartet, nicht bereit in der Warnfarbe: Es wurde nichts zurückgerollt, und es ist kein Erfolg.

Details: `qhost help runs`, `man qhost-stack-runs`.
