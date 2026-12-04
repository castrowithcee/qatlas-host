---
title: Dem Remote folgen
keywords: [folgen, mergen, Remote, abgezweigt, lokale Commits, gesichert, Ref, Branch, Abruf]
---
# Dem Remote folgen

Ein Stack-Ordner, dessen Arbeitskopie Commits hat, die dem Remote-Zweig fehlen, etwa nach einem abgebrochenen git pull mit lokalem Commit, kann dem Remote nicht folgen: Updates und Einstellungen verweigern, und der Abruf scheitert. {follow} in der Zeile des Ordners bietet den Ausweg. Die Taste erscheint nur bei einem Ordner, dessen Abruf aus diesem Grund scheiterte.

- Die erste Frage bittet, den Plan zu lesen. Nichts ändert sich. Ohne root zeigt sie den sudo-Befehl, den Ja ausführt.
- Die zweite Frage nennt die lokalen Commits und die Stacks, die neu ausgerollt werden, und fragt, ob gefolgt werden soll. {yes} sichert die Commits unter einem eigenen Ref und setzt den Zweig auf den Remote-Commit. Nicht committete Änderungen bleiben.
- Das Ergebnis nennt den Ref. Er bleibt, bis du ihn von Hand löschst, und `qhost source log` listet ihn.
- {no} bricht ab, und {enter} nimmt die markierte Antwort, nämlich Abbrechen.

Ist der Zweig oder das Remote seit dem Plan weitergerückt, läuft ein Lauf, hat ein betroffener Stack lokale Änderungen oder ist ein Merge, Rebase oder Cherry-pick offen, ändert sich nichts und der Hinweis nennt den Grund.

{merge} bietet den anderen Ausweg: Er behält die lokalen Commits im Zweig. Er stellt dieselben zwei Fragen. {yes} bei der zweiten macht aus den lokalen Commits und dem Remote-Commit einen Merge-Commit, pusht ihn und setzt den Zweig darauf. Das Ergebnis nennt den Merge-Commit. Der Push lässt sich nicht zurücknehmen. Haben beide Seiten dieselbe Datei geändert, steckt ein Secret in einem lokalen Commit oder ist git älter als 2.38, ändert sich nichts und der Hinweis nennt den Grund.

Details: `qhost help sources`, `man qhost-source-follow-remote`, `man qhost-source-merge-remote`.
